package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// jobCols lists the jobs columns scanJob reads, in order.
const jobCols = `id, state, source_kind, guild_id, channel_id, channel_name, channel_kind, message_id,
	source_url, can_post, mentioner_id, mentioner_name, project_repo, previous_job_id, timeline_markdown,
	links_json, category, skip_reason, post_error, posted_reply, posted_message_id, posted_at, lease_id,
	lease_expires_at, lease_expiry_count, created_at, updated_at, finished_at, purged_at`

// jobColsQualified is jobCols for queries that join other tables.
var jobColsQualified = "jobs." + strings.ReplaceAll(strings.Join(strings.Fields(jobCols), " "), ", ", ", jobs.")

type rowScanner interface{ Scan(dest ...any) error }

func scanJob(r rowScanner) (domain.Job, error) {
	var (
		j                                       domain.Job
		state, kind, chKind, links              string
		canPost                                 int
		prev, postedAt, leaseExp, finished, pur sql.NullInt64
		leaseID                                 sql.NullString
		created, updated                        int64
	)
	err := r.Scan(&j.ID, &state, &kind, &j.Source.GuildID, &j.Source.ChannelID, &j.Source.ChannelName,
		&chKind, &j.Source.MessageID, &j.Source.URL, &canPost, &j.Mentioner.ID, &j.Mentioner.Name,
		&j.ProjectRepo, &prev, &j.TimelineMarkdown, &links, &j.Category, &j.SkipReason, &j.PostError,
		&j.PostedReply, &j.PostedMessageID, &postedAt, &leaseID, &leaseExp, &j.LeaseExpiryCount,
		&created, &updated, &finished, &pur)
	if err != nil {
		return domain.Job{}, err
	}
	j.State = domain.JobState(state)
	j.Source.Kind = domain.SourceKind(kind)
	j.Source.ChannelKind = domain.ChannelKind(chKind)
	j.CanPost = canPost != 0
	if prev.Valid {
		id := domain.JobID(prev.Int64)
		j.PreviousJobID = &id
	}
	j.Links = []string{}
	if links != "" {
		if err := json.Unmarshal([]byte(links), &j.Links); err != nil {
			return domain.Job{}, fmt.Errorf("job %d links: %w", j.ID, err)
		}
	}
	if leaseID.Valid && leaseExp.Valid {
		j.Lease = &domain.Lease{ID: domain.LeaseID(leaseID.String), ExpiresAt: store.FromMs(leaseExp.Int64)}
	}
	j.PostedAt = store.FromMsNull(postedAt)
	j.CreatedAt = store.FromMs(created)
	j.UpdatedAt = store.FromMs(updated)
	j.FinishedAt = store.FromMsNull(finished)
	j.PurgedAt = store.FromMsNull(pur)
	return j, nil
}

func getJob(ctx context.Context, q store.DBTX, id domain.JobID) (domain.Job, error) {
	j, err := scanJob(q.QueryRowContext(ctx, `SELECT `+jobCols+` FROM jobs WHERE id = ?`, int64(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, NotFound("job %d not found", id)
	}
	return j, err
}

// transition applies event to the job's current state through domain.Next,
// clears the lease and stamps updated_at (and finished_at on terminal states).
// A missing arrow is ErrConflict. It returns the new state.
func transition(ctx context.Context, tx *sql.Tx, id domain.JobID, ev domain.JobEvent, now time.Time) (domain.JobState, error) {
	var cur string
	err := tx.QueryRowContext(ctx, `SELECT state FROM jobs WHERE id = ?`, int64(id)).Scan(&cur)
	if errors.Is(err, sql.ErrNoRows) {
		return "", NotFound("job %d not found", id)
	}
	if err != nil {
		return "", err
	}
	to, ok := domain.Next(domain.JobState(cur), ev)
	if !ok {
		return "", Conflict("job %d is %s, so it cannot %s", id, cur, strings.ReplaceAll(string(ev), "_", " "))
	}
	var finished any
	if to.Terminal() {
		finished = store.Ms(now)
	}
	_, err = tx.ExecContext(ctx, `UPDATE jobs SET state = ?, updated_at = ?, finished_at = COALESCE(?, finished_at),
		lease_id = NULL, lease_expires_at = NULL WHERE id = ?`, string(to), store.Ms(now), finished, int64(id))
	return to, err
}

// ---- claim and lease ----------------------------------------------------

// claimOldestPending reserves the oldest pending job in one statement, so two
// concurrent claims can never get the same job. It returns 0 when none waits.
func (s *Service) claimOldestPending(ctx context.Context, leaseID domain.LeaseID, now, expires time.Time) (domain.JobID, error) {
	to, _ := domain.Next(domain.JobStatePending, domain.JobEventClaim)
	var id int64
	err := s.store.DB.QueryRowContext(ctx, `UPDATE jobs SET state = ?, lease_id = ?, lease_expires_at = ?, updated_at = ?
		WHERE state = ? AND id = (SELECT id FROM jobs WHERE state = ? ORDER BY created_at, id LIMIT 1)
		RETURNING id`, string(to), string(leaseID), store.Ms(expires), store.Ms(now),
		string(domain.JobStatePending), string(domain.JobStatePending)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return domain.JobID(id), err
}

// withLease runs mutate inside a transaction on the job held by leaseID. The
// lease must be the job's current live lease; otherwise ErrLeaseInvalid. The
// job moves by event unless it is progress, which keeps it claimed.
func (s *Service) withLease(ctx context.Context, leaseID domain.LeaseID, ev domain.JobEvent, mutate func(tx *sql.Tx, id domain.JobID, now time.Time) error) (domain.JobID, domain.JobState, error) {
	var (
		id    domain.JobID
		state domain.JobState
	)
	now := s.clock.Now()
	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		var raw int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM jobs WHERE lease_id = ? AND state = ? AND lease_expires_at > ?`,
			string(leaseID), string(domain.JobStateClaimed), store.Ms(now)).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return LeaseInvalid("lease_id %q is not the job's current live lease: it is unknown, expired or already used. Call claim_job again.", leaseID)
		}
		if err != nil {
			return err
		}
		id = domain.JobID(raw)
		if ev == domain.JobEventProgress {
			state = domain.JobStateClaimed
		} else if state, err = transition(ctx, tx, id, ev, now); err != nil {
			return err
		}
		return mutate(tx, id, now)
	})
	return id, state, err
}

// expireLease applies one expiry to a claimed job whose lease is overdue. It
// reports the new state, or "" when the job was no longer an overdue claim.
func (s *Service) expireLease(ctx context.Context, id domain.JobID, now time.Time) (domain.JobState, error) {
	var to domain.JobState
	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		var (
			state string
			exp   sql.NullInt64
			count int
		)
		err := tx.QueryRowContext(ctx, `SELECT state, lease_expires_at, lease_expiry_count FROM jobs WHERE id = ?`,
			int64(id)).Scan(&state, &exp, &count)
		if err != nil {
			return err
		}
		if domain.JobState(state) != domain.JobStateClaimed || !exp.Valid || exp.Int64 > store.Ms(now) {
			return nil
		}
		if to, err = transition(ctx, tx, id, domain.LeaseExpiryEvent(count), now); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE jobs SET lease_expiry_count = ? WHERE id = ?`, count+1, int64(id))
		return err
	})
	return to, err
}

func (s *Service) overdueLeases(ctx context.Context, now time.Time) ([]domain.JobID, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id FROM jobs WHERE state = ? AND lease_expires_at <= ? ORDER BY id`,
		string(domain.JobStateClaimed), store.Ms(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []domain.JobID
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, domain.JobID(id))
	}
	return ids, rows.Err()
}

func jobTarget(id domain.JobID) string { return "job:" + id.String() }

// ---- child rows -----------------------------------------------------------

func listUpdates(ctx context.Context, q store.DBTX, id domain.JobID) ([]domain.JobUpdate, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, job_id, message_id, author_id, author_name, at, markdown
		FROM job_updates WHERE job_id = ? ORDER BY at, id`, int64(id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.JobUpdate{}
	for rows.Next() {
		var u domain.JobUpdate
		var at int64
		if err := rows.Scan(&u.ID, &u.JobID, &u.MessageID, &u.Author.ID, &u.Author.Name, &at, &u.Markdown); err != nil {
			return nil, err
		}
		u.At = store.FromMs(at)
		out = append(out, u)
	}
	return out, rows.Err()
}

func listAttachments(ctx context.Context, q store.DBTX, id domain.JobID) ([]domain.Attachment, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, job_id, update_id, filename, content_type, size, path, created_at
		FROM attachments WHERE job_id = ? ORDER BY id`, int64(id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func scanAttachment(r rowScanner) (domain.Attachment, error) {
	var a domain.Attachment
	var upd sql.NullInt64
	var created int64
	if err := r.Scan(&a.ID, &a.JobID, &upd, &a.Filename, &a.ContentType, &a.Size, &a.Path, &created); err != nil {
		return domain.Attachment{}, err
	}
	if upd.Valid {
		v := upd.Int64
		a.UpdateID = &v
	}
	a.CreatedAt = store.FromMs(created)
	return a, nil
}

func listDecisions(ctx context.Context, q store.DBTX, id domain.JobID) ([]domain.DecisionRequest, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, job_id, question, options_json, answer, answered_at, created_at
		FROM decision_requests WHERE job_id = ? ORDER BY id`, int64(id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.DecisionRequest{}
	for rows.Next() {
		var d domain.DecisionRequest
		var opts string
		var answer sql.NullString
		var answeredAt sql.NullInt64
		var created int64
		if err := rows.Scan(&d.ID, &d.JobID, &d.Question, &opts, &answer, &answeredAt, &created); err != nil {
			return nil, err
		}
		d.Options = []string{}
		if err := json.Unmarshal([]byte(opts), &d.Options); err != nil {
			return nil, fmt.Errorf("decision %d options: %w", d.ID, err)
		}
		if answer.Valid {
			d.Answer = &answer.String
		}
		d.AnsweredAt = store.FromMsNull(answeredAt)
		d.CreatedAt = store.FromMs(created)
		out = append(out, d)
	}
	return out, rows.Err()
}

// getResult returns the job's result, or nil before submit_result.
func getResult(ctx context.Context, q store.DBTX, id domain.JobID) (*domain.Result, error) {
	var r domain.Result
	var arts string
	var created int64
	err := q.QueryRowContext(ctx, `SELECT job_id, category, confidence, summary, artifacts_json, draft_reply,
		approved_reply, created_at FROM results WHERE job_id = ?`, int64(id)).
		Scan(&r.JobID, &r.Category, &r.Confidence, &r.Summary, &arts, &r.DraftReply, &r.ApprovedReply, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Artifacts = []domain.Artifact{}
	if err := json.Unmarshal([]byte(arts), &r.Artifacts); err != nil {
		return nil, fmt.Errorf("job %d artifacts: %w", id, err)
	}
	r.CreatedAt = store.FromMs(created)
	return &r, nil
}

func listCategories(ctx context.Context, q store.DBTX) ([]domain.Category, error) {
	rows, err := q.QueryContext(ctx, `SELECT name, description, playbook, sort_order FROM categories ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Category{}
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.Name, &c.Description, &c.Playbook, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func categoryExists(ctx context.Context, q store.DBTX, name string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE name = ?`, name).Scan(&n)
	return n > 0, err
}

// ---- owner list and detail ---------------------------------------------------

func (s *Service) listJobSummaries(ctx context.Context, states []domain.JobState, beforeID int64, limit int) ([]api.JobSummary, error) {
	var where []string
	var args []any
	if len(states) > 0 {
		marks := make([]string, len(states))
		for i, st := range states {
			marks[i] = "?"
			args = append(args, string(st))
		}
		where = append(where, "jobs.state IN ("+strings.Join(marks, ",")+")")
	}
	if beforeID > 0 {
		where = append(where, "jobs.id < ?")
		args = append(args, beforeID)
	}
	q := `SELECT ` + jobColsQualified + `, r.summary, r.confidence, r.artifacts_json,
		(SELECT d.question FROM decision_requests d WHERE d.job_id = jobs.id AND d.answer IS NULL ORDER BY d.id DESC LIMIT 1)
		FROM jobs LEFT JOIN results r ON r.job_id = jobs.id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY jobs.id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.store.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []api.JobSummary{}
	for rows.Next() {
		var (
			summary  sql.NullString
			conf     sql.NullFloat64
			arts     sql.NullString
			question sql.NullString
		)
		// jobCols fields followed by the four joined columns.
		j, err := scanJobWith(rows, &summary, &conf, &arts, &question)
		if err != nil {
			return nil, err
		}
		sum := summaryOf(j)
		sum.Summary = summary.String
		if arts.Valid {
			if err := json.Unmarshal([]byte(arts.String), &sum.Artifacts); err != nil {
				return nil, fmt.Errorf("job %d artifacts: %w", j.ID, err)
			}
		}
		if conf.Valid {
			sum.Confidence = &conf.Float64
		}
		if j.State == domain.JobStateNeedsDecision {
			sum.Question = question.String
		}
		out = append(out, sum)
	}
	return out, rows.Err()
}

// scanJobWith scans a jobCols row followed by extra trailing columns.
func scanJobWith(r *sql.Rows, extra ...any) (domain.Job, error) {
	return scanJob(extraScanner{r: r, extra: extra})
}

type extraScanner struct {
	r     *sql.Rows
	extra []any
}

func (e extraScanner) Scan(dest ...any) error { return e.r.Scan(append(dest, e.extra...)...) }

func summaryOf(j domain.Job) api.JobSummary {
	return api.JobSummary{
		ID: j.ID, State: j.State, Source: j.Source, Mentioner: j.Mentioner, ProjectRepo: j.ProjectRepo,
		PreviousJobID: j.PreviousJobID, Category: j.Category, SkipReason: j.SkipReason, PostError: j.PostError,
		Artifacts: []domain.Artifact{},
		CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt,
	}
}

func (s *Service) jobDetail(ctx context.Context, q store.DBTX, id domain.JobID) (api.JobDetail, error) {
	j, err := getJob(ctx, q, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	updates, err := listUpdates(ctx, q, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	atts, err := listAttachments(ctx, q, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	decisions, err := listDecisions(ctx, q, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	res, err := getResult(ctx, q, id)
	if err != nil {
		return api.JobDetail{}, err
	}

	d := api.JobDetail{
		JobSummary:       summaryOf(j),
		CanPost:          j.CanPost,
		TimelineMarkdown: j.TimelineMarkdown,
		Links:            j.Links,
		Updates:          make([]api.UpdateView, 0, len(updates)),
		Attachments:      make([]api.AttachmentView, 0, len(atts)),
		Decisions:        make([]api.DecisionView, 0, len(decisions)),
		PostedReply:      j.PostedReply,
		PostedAt:         j.PostedAt,
		Purged:           j.PurgedAt != nil,
	}
	if j.State == domain.JobStateClaimed && j.Lease != nil {
		exp := j.Lease.ExpiresAt
		d.LeaseExpiresAt = &exp
	}
	for _, u := range updates {
		d.Updates = append(d.Updates, api.UpdateView{ID: u.ID, At: u.At, Author: u.Author, Markdown: u.Markdown})
	}
	for _, a := range atts {
		d.Attachments = append(d.Attachments, api.AttachmentView{
			ID: a.ID.String(), Filename: a.Filename, ContentType: a.ContentType, Size: a.Size,
			URL: fmt.Sprintf("/api/jobs/%d/attachments/%d", j.ID, a.ID), UpdateID: a.UpdateID,
		})
	}
	for _, dr := range decisions {
		d.Decisions = append(d.Decisions, api.DecisionView{
			ID: dr.ID, Question: dr.Question, Options: dr.Options, Answer: dr.Answer,
			AnsweredAt: dr.AnsweredAt, CreatedAt: dr.CreatedAt,
		})
		if j.State == domain.JobStateNeedsDecision && dr.Answer == nil {
			d.Question = dr.Question
		}
	}
	if res != nil {
		d.Summary = res.Summary
		conf := res.Confidence
		d.Confidence = &conf
		d.Artifacts = res.Artifacts
		d.Result = &api.ResultView{Category: res.Category, Confidence: res.Confidence, Summary: res.Summary,
			Artifacts: res.Artifacts, DraftReply: res.DraftReply, ApprovedReply: res.ApprovedReply, CreatedAt: res.CreatedAt}
	}
	return d, nil
}

func (s *Service) statusCounts(ctx context.Context) (map[domain.JobState]int, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT state, COUNT(*) FROM jobs
		WHERE state IN ('awaiting_project','awaiting_approval','needs_decision','stalled') GROUP BY state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[domain.JobState]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[domain.JobState(st)] = n
	}
	return out, rows.Err()
}

// ---- retention ------------------------------------------------------------

// purgeJob clears the conversation content of one terminal job and returns
// the attachment files to delete once the transaction has committed.
func purgeJob(ctx context.Context, tx *sql.Tx, id domain.JobID, now time.Time) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT path FROM attachments WHERE job_id = ?`, int64(id))
	if err != nil {
		return nil, err
	}
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return nil, err
		}
		paths = append(paths, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	stmts := []string{
		`DELETE FROM attachments WHERE job_id = ?1`,
		`DELETE FROM job_updates WHERE job_id = ?1`,
		`DELETE FROM decision_requests WHERE job_id = ?1`,
		`UPDATE results SET draft_reply = '', approved_reply = '' WHERE job_id = ?1`,
		`UPDATE jobs SET timeline_markdown = '', links_json = '[]', progress_note = '', purged_at = ` +
			fmt.Sprint(store.Ms(now)) + ` WHERE id = ?1`,
	}
	for _, q := range stmts {
		if _, err := tx.ExecContext(ctx, q, int64(id)); err != nil {
			return nil, err
		}
	}
	return paths, nil
}
