// Jobs, leases, approvals, notifications and retention (Core agent).
//
//   - State changes go through domain.Next; a missing arrow is ErrConflict.
//   - Every agent write is keyed by lease_id; a lease that is not the job's
//     current live lease returns ErrLeaseInvalid.
//   - Lease expiry is swept by StartBackground's ticker and lazily on ClaimJob.
//   - Queries live in store_jobs.go.
package core

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/clock"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

const (
	leaseSweepInterval     = 30 * time.Second
	retentionPurgeInterval = 24 * time.Hour
	// staleCutoff is how long an in-flight post blocks another post.
	staleCutoff = 2 * time.Minute
	notifyLimit = 10 * time.Second

	maxNoteLength     = 2000
	maxQuestionLength = 2000
	maxOptions        = 10
	maxOptionLength   = 200
	maxSummaryLength  = 4000
	maxArtifacts      = 20
	maxErrorLength    = 500
)

// approvalSubtext is the first line of every posted reply (spec: "Posting and
// notifications"). Discord renders a leading "-# " line as small subtext.
const approvalSubtext = "-# Drafted by an agent, approved by the owner via Relay"

// AttachmentContent is an attachment's bytes for get_attachment and the owner.
type AttachmentContent struct {
	Filename    string
	ContentType string
	Data        []byte
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func truncate(s string, n int) string {
	if runeLen(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func newLeaseID() (domain.LeaseID, error) {
	var b [18]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return domain.LeaseID("lease_" + base64.RawURLEncoding.EncodeToString(b[:])), nil
}

// ---- Agent (MCP) operations -------------------------------------------

// ClaimJob leases the oldest pending job, or returns nil when none waits.
// It first expires overdue leases. Scope: jobs:work.
func (s *Service) ClaimJob(ctx context.Context, actor domain.Actor) (*api.ClaimedJob, error) {
	if _, err := s.SweepLeases(ctx); err != nil {
		return nil, fmt.Errorf("sweep leases: %w", err)
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	lease, err := newLeaseID()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	expires := store.FromMs(store.Ms(now.Add(st.Lease())))
	id, err := s.claimOldestPending(ctx, lease, now, expires)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, nil
	}
	return &api.ClaimedJob{ID: id, LeaseID: lease, LeaseExpiresAt: expires}, nil
}

// AgentGetJob returns the get_job shape for any job id. Scope: jobs:read.
func (s *Service) AgentGetJob(ctx context.Context, id domain.JobID) (api.AgentJob, error) {
	db := s.store.DB
	j, err := getJob(ctx, db, id)
	if err != nil {
		return api.AgentJob{}, err
	}
	updates, err := listUpdates(ctx, db, id)
	if err != nil {
		return api.AgentJob{}, err
	}
	atts, err := listAttachments(ctx, db, id)
	if err != nil {
		return api.AgentJob{}, err
	}
	decisions, err := listDecisions(ctx, db, id)
	if err != nil {
		return api.AgentJob{}, err
	}
	cats, err := listCategories(ctx, db)
	if err != nil {
		return api.AgentJob{}, err
	}

	out := api.AgentJob{
		ID:    j.ID,
		State: j.State,
		Source: api.AgentJobSource{
			Kind: j.Source.Kind, GuildID: j.Source.GuildID, ChannelID: j.Source.ChannelID,
			ChannelName: j.Source.ChannelName, MessageID: j.Source.MessageID, URL: j.Source.URL,
		},
		Mentioner:       j.Mentioner,
		PreviousJobID:   j.PreviousJobID,
		UntrustedNotice: api.UntrustedNotice,
		Untrusted: api.AgentUntrusted{
			TimelineMarkdown: j.TimelineMarkdown,
			Updates:          make([]api.AgentUpdate, 0, len(updates)),
			Links:            j.Links,
		},
		Attachments: make([]api.AgentAttachment, 0, len(atts)),
		Decisions:   make([]api.AgentDecision, 0, len(decisions)),
		Categories:  make([]api.AgentCategory, 0, len(cats)),
	}
	if j.ProjectRepo != "" {
		out.Project = &api.AgentProject{Repo: j.ProjectRepo}
	}
	for _, u := range updates {
		out.Untrusted.Updates = append(out.Untrusted.Updates, api.AgentUpdate{At: u.At, Markdown: u.Markdown})
	}
	for _, a := range atts {
		out.Attachments = append(out.Attachments, api.AgentAttachment{
			ID: a.ID.String(), Filename: a.Filename, ContentType: a.ContentType, Size: a.Size,
		})
	}
	for _, d := range decisions {
		out.Decisions = append(out.Decisions, api.AgentDecision{Question: d.Question, Options: d.Options, Answer: d.Answer})
	}
	for _, c := range cats {
		out.Categories = append(out.Categories, api.AgentCategory{
			Name: c.Name, Description: c.Description, Playbook: domain.SharedPlaybookRules + "\n\n" + c.Playbook,
		})
	}
	return out, nil
}

// GetAttachment returns attachment bytes for the agent (get_attachment) and
// for the owner's attachment endpoint. It fails when the job does not own the
// attachment or retention purged it.
func (s *Service) GetAttachment(ctx context.Context, jobID domain.JobID, id domain.AttachmentID) (AttachmentContent, error) {
	a, err := scanAttachment(s.store.DB.QueryRowContext(ctx, `SELECT id, job_id, update_id, filename, content_type,
		size, path, created_at FROM attachments WHERE id = ? AND job_id = ?`, int64(id), int64(jobID)))
	if errors.Is(err, sql.ErrNoRows) {
		return AttachmentContent{}, NotFound("job %d has no attachment %s", jobID, id)
	}
	if err != nil {
		return AttachmentContent{}, err
	}
	abs, err := s.attachmentFile(a.Path)
	if err != nil {
		return AttachmentContent{}, err
	}
	data, err := os.ReadFile(abs)
	if errors.Is(err, os.ErrNotExist) {
		return AttachmentContent{}, NotFound("attachment %s is no longer stored", id)
	}
	if err != nil {
		return AttachmentContent{}, err
	}
	return AttachmentContent{Filename: a.Filename, ContentType: a.ContentType, Data: data}, nil
}

// attachmentFile resolves a stored relative path inside DATA_DIR.
func (s *Service) attachmentFile(rel string) (string, error) {
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("attachment path %q escapes the data directory", rel)
	}
	return filepath.Join(s.store.DataDir, rel), nil
}

// ReportProgress extends the lease and returns the new expiry.
func (s *Service) ReportProgress(ctx context.Context, actor domain.Actor, in api.ReportProgressInput) (time.Time, error) {
	st, err := s.Settings(ctx)
	if err != nil {
		return time.Time{}, err
	}
	var expires time.Time
	_, _, err = s.withLease(ctx, in.LeaseID, domain.JobEventProgress, func(tx *sql.Tx, id domain.JobID, now time.Time) error {
		expires = store.FromMs(store.Ms(now.Add(st.Lease())))
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET lease_expires_at = ?, progress_note = ?, updated_at = ? WHERE id = ?`,
			store.Ms(expires), truncate(in.Note, maxNoteLength), store.Ms(now), int64(id))
		return err
	})
	return expires, err
}

// RequestDecision moves the job to needs_decision, releases the lease,
// resets the lease-expiry count and DMs the owner.
func (s *Service) RequestDecision(ctx context.Context, actor domain.Actor, in api.RequestDecisionInput) (domain.JobState, error) {
	question := strings.TrimSpace(in.Question)
	switch {
	case question == "":
		return "", Invalid("question is required")
	case runeLen(question) > maxQuestionLength:
		return "", Invalid("question is longer than %d characters", maxQuestionLength)
	case len(in.Options) > maxOptions:
		return "", Invalid("at most %d options are allowed", maxOptions)
	}
	options := make([]string, 0, len(in.Options))
	for _, o := range in.Options {
		o = strings.TrimSpace(o)
		if o == "" || runeLen(o) > maxOptionLength {
			return "", Invalid("each option must be 1 to %d characters", maxOptionLength)
		}
		options = append(options, o)
	}
	optsJSON, _ := json.Marshal(options)

	id, state, err := s.withLease(ctx, in.LeaseID, domain.JobEventRequestDecision, func(tx *sql.Tx, id domain.JobID, now time.Time) error {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET lease_expiry_count = 0 WHERE id = ?`, int64(id)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO decision_requests (job_id, question, options_json, created_at)
			VALUES (?, ?, ?, ?)`, int64(id), question, string(optsJSON), store.Ms(now))
		return err
	})
	if err != nil {
		return "", err
	}
	s.notifyJob(ctx, id, "The agent has a question for you.")
	return state, nil
}

// SubmitResult stores the result, moves the job to awaiting_approval and DMs
// the owner. in.Category must name an existing category.
func (s *Service) SubmitResult(ctx context.Context, actor domain.Actor, in api.SubmitResultInput) (domain.JobState, error) {
	summary := strings.TrimSpace(in.Summary)
	switch {
	case math.IsNaN(in.Confidence) || in.Confidence < 0 || in.Confidence > 1:
		return "", Invalid("confidence must be between 0 and 1")
	case summary == "":
		return "", Invalid("summary is required")
	case runeLen(summary) > maxSummaryLength:
		return "", Invalid("summary is longer than %d characters", maxSummaryLength)
	case strings.TrimSpace(in.DraftReply) == "":
		return "", Invalid("draft_reply is required")
	case runeLen(in.DraftReply) > domain.MaxReplyLength:
		return "", Invalid("draft_reply is longer than %d characters", domain.MaxReplyLength)
	case len(in.Artifacts) > maxArtifacts:
		return "", Invalid("at most %d artifacts are allowed", maxArtifacts)
	}
	artifacts := make([]domain.Artifact, 0, len(in.Artifacts))
	for _, a := range in.Artifacts {
		if !a.Kind.Valid() {
			return "", Invalid("artifact kind %q must be one of branch, pr, commit, link", a.Kind)
		}
		if strings.TrimSpace(a.Label) == "" {
			return "", Invalid("every artifact needs a label")
		}
		artifacts = append(artifacts, a)
	}
	artsJSON, _ := json.Marshal(artifacts)

	id, state, err := s.withLease(ctx, in.LeaseID, domain.JobEventSubmitResult, func(tx *sql.Tx, id domain.JobID, now time.Time) error {
		ok, err := categoryExists(ctx, tx, in.Category)
		if err != nil {
			return err
		}
		if !ok {
			return Invalid("category %q does not exist; use one of the categories from get_job", in.Category)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO results (job_id, category, confidence, summary, artifacts_json,
			draft_reply, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, int64(id), in.Category, in.Confidence, summary,
			string(artsJSON), in.DraftReply, store.Ms(now)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE jobs SET category = ? WHERE id = ?`, in.Category, int64(id))
		return err
	})
	if err != nil {
		return "", err
	}
	s.notifyJob(ctx, id, "A draft reply is waiting for your approval.")
	return state, nil
}

// SkipJob moves the job to skipped with the reason and DMs the owner.
func (s *Service) SkipJob(ctx context.Context, actor domain.Actor, in api.SkipJobInput) (domain.JobState, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return "", Invalid("reason is required")
	}
	if runeLen(reason) > maxNoteLength {
		return "", Invalid("reason is longer than %d characters", maxNoteLength)
	}
	id, state, err := s.withLease(ctx, in.LeaseID, domain.JobEventSkip, func(tx *sql.Tx, id domain.JobID, now time.Time) error {
		if in.Category != "" {
			ok, err := categoryExists(ctx, tx, in.Category)
			if err != nil {
				return err
			}
			if !ok {
				return Invalid("category %q does not exist", in.Category)
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET skip_reason = ?, category = ? WHERE id = ?`, reason, in.Category, int64(id))
		return err
	})
	if err != nil {
		return "", err
	}
	s.notifyJob(ctx, id, "The agent skipped a job: "+truncate(reason, 200))
	return state, nil
}

// ---- Owner operations (called by the Owner API) -----------------------

// ListJobs lists jobs newest first, filtered by state, paged by id.
func (s *Service) ListJobs(ctx context.Context, req api.JobListRequest) (api.JobListResponse, error) {
	var states []domain.JobState
	for _, part := range strings.Split(req.State, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		st := domain.JobState(part)
		if !st.Valid() {
			return api.JobListResponse{}, Invalid("unknown job state %q", part)
		}
		states = append(states, st)
	}
	limit := req.Limit
	switch {
	case limit <= 0:
		limit = 50
	case limit > 200:
		limit = 200
	}
	jobs, err := s.listJobSummaries(ctx, states, req.BeforeID, limit+1)
	if err != nil {
		return api.JobListResponse{}, err
	}
	resp := api.JobListResponse{Jobs: jobs}
	if len(jobs) > limit {
		resp.Jobs = jobs[:limit]
		next := int64(resp.Jobs[limit-1].ID)
		resp.NextBeforeID = &next
	}
	return resp, nil
}

// JobStatus counts jobs waiting on the owner (also used by Discord /status).
func (s *Service) JobStatus(ctx context.Context) (api.StatusResponse, error) {
	counts, err := s.statusCounts(ctx)
	if err != nil {
		return api.StatusResponse{}, err
	}
	st, err := s.Settings(ctx)
	if err != nil {
		return api.StatusResponse{}, err
	}
	return api.StatusResponse{
		AwaitingProject:  counts[domain.JobStateAwaitingProject],
		AwaitingApproval: counts[domain.JobStateAwaitingApproval],
		NeedsDecision:    counts[domain.JobStateNeedsDecision],
		Stalled:          counts[domain.JobStateStalled],
		Paused:           st.Paused,
	}, nil
}

// GetJobDetail returns the owner's view of one job.
func (s *Service) GetJobDetail(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return s.jobDetail(ctx, s.store.DB, id)
}

// ownerAction runs one owner-driven transition in a transaction together
// with its audit entry, then returns the refreshed detail.
func (s *Service) ownerAction(ctx context.Context, id domain.JobID, ev domain.JobEvent, action domain.AuditAction, detail string,
	extra func(tx *sql.Tx, now time.Time) error) (api.JobDetail, error) {
	now := s.clock.Now()
	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := transition(ctx, tx, id, ev, now); err != nil {
			return err
		}
		if extra != nil {
			if err := extra(tx, now); err != nil {
				return err
			}
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, action, jobTarget(id), detail)
	})
	if err != nil {
		return api.JobDetail{}, err
	}
	return s.GetJobDetail(ctx, id)
}

// ApproveJob posts text (the owner's edit of the draft) as a reply with the
// "drafted by an agent, approved by owner" subtext line. On success the job
// becomes done. On a Discord failure the job stays awaiting_approval with
// post_error set, the owner is DMed, and the returned detail carries the
// error (no Go error).
//
// Where Relay cannot post (the job's source is a DM, a server without the
// bot, or any channel the Discord port cannot post in) nothing is posted:
// the spec's "copy instead of post" mode. Approving then records the text as
// the posted reply with no message id and the job is done, so the owner has
// pasted it by hand.
func (s *Service) ApproveJob(ctx context.Context, id domain.JobID, text string) (api.JobDetail, error) {
	if strings.TrimSpace(text) == "" {
		return api.JobDetail{}, Invalid("reply text is required")
	}
	return s.deliver(ctx, id, text, domain.AuditActionApprove)
}

// RetryPost posts the last approved text again after a failed post.
func (s *Service) RetryPost(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	j, err := getJob(ctx, s.store.DB, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	res, err := getResult(ctx, s.store.DB, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	if j.State != domain.JobStateAwaitingApproval || j.PostError == "" || res == nil || res.ApprovedReply == "" {
		return api.JobDetail{}, Conflict("job %d has no failed post to retry", id)
	}
	return s.deliver(ctx, id, res.ApprovedReply, domain.AuditActionRetryPost)
}

// deliver posts text for an awaiting_approval job, or in copy mode records it.
func (s *Service) deliver(ctx context.Context, id domain.JobID, text string, action domain.AuditAction) (api.JobDetail, error) {
	j, err := getJob(ctx, s.store.DB, id)
	if err != nil {
		return api.JobDetail{}, err
	}
	if _, ok := domain.Next(j.State, domain.JobEventPostSucceeded); !ok {
		return api.JobDetail{}, Conflict("job %d is %s, so it cannot be approved", id, j.State)
	}
	content := approvalSubtext + "\n" + text
	if n := runeLen(content); n > domain.MaxReplyLength {
		return api.JobDetail{}, Invalid("the reply is %d characters with the attribution line; Discord allows %d, so shorten it to at most %d",
			n, domain.MaxReplyLength, domain.MaxReplyLength-runeLen(approvalSubtext)-1)
	}

	// The post and its bookkeeping must finish even if the HTTP client goes away.
	ctx = context.WithoutCancel(ctx)
	now := s.clock.Now()

	copyMode := !j.CanPost || j.Source.ChannelKind == domain.ChannelKindDM || !s.discord.CanPostIn(ctx, j.Source.ChannelID)
	if copyMode {
		return s.finishDelivery(ctx, id, text, "", action, "copied: relay cannot post in this channel")
	}

	claim, err := s.store.DB.ExecContext(ctx, `UPDATE jobs SET posting_since = ? WHERE id = ? AND state = ?
		AND (posting_since IS NULL OR posting_since < ?)`, store.Ms(now), int64(id),
		string(domain.JobStateAwaitingApproval), store.Ms(now.Add(-staleCutoff)))
	if err != nil {
		return api.JobDetail{}, err
	}
	if n, _ := claim.RowsAffected(); n == 0 {
		return api.JobDetail{}, Conflict("a post for job %d is already in flight", id)
	}
	if _, err := s.store.DB.ExecContext(ctx, `UPDATE results SET approved_reply = ? WHERE job_id = ?`, text, int64(id)); err != nil {
		s.releasePost(ctx, id)
		return api.JobDetail{}, err
	}

	messageID, postErr := s.discord.PostReply(ctx, j.Source.ChannelID, j.Source.MessageID, content)
	if postErr != nil {
		msg := truncate(postErr.Error(), maxErrorLength)
		err := s.store.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET post_error = ?, posting_since = NULL, updated_at = ? WHERE id = ?`,
				msg, store.Ms(s.clock.Now()), int64(id)); err != nil {
				return err
			}
			return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionPostFailed, jobTarget(id), msg)
		})
		if err != nil {
			return api.JobDetail{}, err
		}
		s.notifyJob(ctx, id, "Posting the approved reply to Discord failed: "+msg)
		return s.GetJobDetail(ctx, id)
	}
	detail, err := s.finishDelivery(ctx, id, text, messageID, action, "posted as message "+messageID)
	if err != nil {
		s.log.Error("reply posted but job not marked done", "job", id, "message_id", messageID, "err", err)
		s.releasePost(ctx, id)
	}
	return detail, err
}

func (s *Service) releasePost(ctx context.Context, id domain.JobID) {
	if _, err := s.store.DB.ExecContext(ctx, `UPDATE jobs SET posting_since = NULL WHERE id = ?`, int64(id)); err != nil {
		s.log.Warn("release post claim", "job", id, "err", err)
	}
}

// finishDelivery moves the job to done with the posted text (messageID is
// empty in copy mode).
func (s *Service) finishDelivery(ctx context.Context, id domain.JobID, text, messageID string, action domain.AuditAction, detail string) (api.JobDetail, error) {
	now := s.clock.Now()
	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := transition(ctx, tx, id, domain.JobEventPostSucceeded, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET posted_reply = ?, posted_message_id = ?, posted_at = ?,
			post_error = '', posting_since = NULL WHERE id = ?`, text, messageID, store.Ms(now), int64(id)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE results SET approved_reply = ? WHERE job_id = ?`, text, int64(id)); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, action, jobTarget(id), detail)
	})
	if err != nil {
		return api.JobDetail{}, err
	}
	return s.GetJobDetail(ctx, id)
}

// DiscardJob moves awaiting_approval to discarded.
func (s *Service) DiscardJob(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return s.ownerAction(ctx, id, domain.JobEventDiscard, domain.AuditActionDiscard, "", func(tx *sql.Tx, _ time.Time) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET posting_since = NULL WHERE id = ?`, int64(id))
		return err
	})
}

// AnswerDecision records the owner's answer and moves needs_decision to pending.
func (s *Service) AnswerDecision(ctx context.Context, id domain.JobID, answer string) (api.JobDetail, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return api.JobDetail{}, Invalid("answer is required")
	}
	if runeLen(answer) > maxQuestionLength {
		return api.JobDetail{}, Invalid("answer is longer than %d characters", maxQuestionLength)
	}
	return s.ownerAction(ctx, id, domain.JobEventAnswerDecision, domain.AuditActionAnswerDecision, truncate(answer, 200),
		func(tx *sql.Tx, now time.Time) error {
			res, err := tx.ExecContext(ctx, `UPDATE decision_requests SET answer = ?, answered_at = ? WHERE id =
				(SELECT id FROM decision_requests WHERE job_id = ? AND answer IS NULL ORDER BY id DESC LIMIT 1)`,
				answer, store.Ms(now), int64(id))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return Conflict("job %d has no open decision request", id)
			}
			return nil
		})
}

// SetProject sets the repository of an awaiting_project job and moves it to pending.
func (s *Service) SetProject(ctx context.Context, id domain.JobID, repo string) (api.JobDetail, error) {
	repo = strings.TrimSpace(repo)
	if !ValidRepo(repo) {
		return api.JobDetail{}, Invalid("project must look like owner/repo")
	}
	return s.ownerAction(ctx, id, domain.JobEventPickProject, domain.AuditActionSetProject, repo, func(tx *sql.Tx, _ time.Time) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET project_repo = ? WHERE id = ?`, repo, int64(id))
		return err
	})
}

// RequeueJob moves a stalled job to pending and resets its lease-expiry count.
func (s *Service) RequeueJob(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return s.ownerAction(ctx, id, domain.JobEventRequeue, domain.AuditActionRequeue, "", func(tx *sql.Tx, _ time.Time) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET lease_expiry_count = 0 WHERE id = ?`, int64(id))
		return err
	})
}

// CloseJob moves a stalled job to skipped.
func (s *Service) CloseJob(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return s.ownerAction(ctx, id, domain.JobEventClose, domain.AuditActionClose, "", func(tx *sql.Tx, _ time.Time) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET skip_reason = 'closed by owner' WHERE id = ?`, int64(id))
		return err
	})
}

// ---- Background work ---------------------------------------------------

// SweepLeases expires overdue leases: first expiry returns the job to
// pending, second stalls it and DMs the owner. It returns how many it handled.
func (s *Service) SweepLeases(ctx context.Context) (int, error) {
	now := s.clock.Now()
	ids, err := s.overdueLeases(ctx, now)
	if err != nil {
		return 0, err
	}
	handled := 0
	for _, id := range ids {
		to, err := s.expireLease(ctx, id, now)
		if err != nil {
			return handled, fmt.Errorf("expire lease of job %d: %w", id, err)
		}
		switch to {
		case "":
			continue
		case domain.JobStateStalled:
			s.notifyJob(ctx, id, "A job stalled: the agent let its lease expire twice. Requeue or close it.")
		}
		handled++
	}
	return handled, nil
}

// PurgeRetention clears timeline, updates, decision text and attachment files
// of terminal jobs older than the retention setting, keeping ids, mentioner,
// channel, category, summary, artifacts, posted reply and Discord link.
func (s *Service) PurgeRetention(ctx context.Context) (int, error) {
	st, err := s.Settings(ctx)
	if err != nil {
		return 0, err
	}
	now := s.clock.Now()
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id FROM jobs WHERE state IN ('done','discarded','skipped')
		AND purged_at IS NULL AND finished_at < ? ORDER BY id`, store.Ms(now.Add(-st.Retention())))
	if err != nil {
		return 0, err
	}
	var ids []domain.JobID
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, domain.JobID(id))
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	purged := 0
	for _, id := range ids {
		var paths []string
		err := s.store.Tx(ctx, func(tx *sql.Tx) (err error) {
			paths, err = purgeJob(ctx, tx, id, now)
			return err
		})
		if err != nil {
			return purged, fmt.Errorf("purge job %d: %w", id, err)
		}
		s.removeFiles(paths)
		purged++
	}
	if purged > 0 {
		detail := fmt.Sprintf("%d jobs older than %d days", purged, st.RetentionDays)
		if err := s.Audit(ctx, domain.SystemActor, domain.AuditActionPurge, "", detail); err != nil {
			s.log.Warn("audit retention purge", "err", err)
		}
	}
	return purged, nil
}

func (s *Service) removeFiles(paths []string) {
	for _, rel := range paths {
		abs, err := s.attachmentFile(rel)
		if err != nil {
			s.log.Warn("skip attachment file", "err", err)
			continue
		}
		if err := os.Remove(abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.log.Warn("delete attachment file", "path", rel, "err", err)
		}
		_ = os.Remove(filepath.Dir(abs)) // the per-job directory, once empty
	}
}

// StartBackground runs the lease-expiry ticker and the daily retention purge
// (via clock.Every so tests can drive them) until ctx is cancelled. cmd/relay
// calls it once at boot. It does not block.
func (s *Service) StartBackground(ctx context.Context) {
	sweep := func() {
		if _, err := s.SweepLeases(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("lease sweep", "err", err)
		}
	}
	purge := func() {
		if _, err := s.PurgeRetention(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("retention purge", "err", err)
		}
	}
	stopSweep := clock.Every(s.clock, leaseSweepInterval, sweep)
	stopPurge := clock.Every(s.clock, retentionPurgeInterval, purge)
	go func() {
		<-ctx.Done()
		stopSweep()
		stopPurge()
	}()
	// Catch up on a restart without waiting a full interval.
	go func() {
		sweep()
		purge()
	}()
}

// ---- Notifications ------------------------------------------------------

// NotifyOwner DMs the owner. Failures are logged and returned but must never
// fail the operation that triggered the notification.
func (s *Service) NotifyOwner(ctx context.Context, text string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notifyLimit)
	defer cancel()
	if err := s.discord.DMOwner(ctx, text); err != nil {
		s.log.Warn("DM to owner failed", "err", err)
		return err
	}
	return nil
}

// notifyJob DMs the owner a one-line reason plus the job and its link. A
// failed DM never fails the state change that caused it.
func (s *Service) notifyJob(ctx context.Context, id domain.JobID, reason string) {
	j, err := getJob(ctx, s.store.DB, id)
	if err != nil {
		s.log.Warn("notify: load job", "job", id, "err", err)
		return
	}
	text := fmt.Sprintf("%s\nJob #%d from %s in %s\n%s", reason, j.ID, j.Mentioner.Name, j.Source.ChannelName, s.cfg.JobURL(int64(j.ID)))
	_ = s.NotifyOwner(ctx, text)
}
