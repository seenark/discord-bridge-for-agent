package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

const intakeJobColumns = `id, state, source_kind, guild_id, channel_id, channel_name, channel_kind, message_id,
	source_url, can_post, mentioner_id, mentioner_name, project_repo, previous_job_id, timeline_markdown,
	links_json, lease_expiry_count, category, skip_reason, post_error, posted_reply, posted_message_id,
	posted_at, created_at, updated_at, finished_at, purged_at`

func scanIntakeJob(row interface{ Scan(...any) error }) (*domain.Job, error) {
	var (
		j                           domain.Job
		canPost                     int
		prev, posted, finished, pur sql.NullInt64
		created, updated            int64
		links                       string
	)
	err := row.Scan(&j.ID, &j.State, &j.Source.Kind, &j.Source.GuildID, &j.Source.ChannelID, &j.Source.ChannelName,
		&j.Source.ChannelKind, &j.Source.MessageID, &j.Source.URL, &canPost, &j.Mentioner.ID, &j.Mentioner.Name,
		&j.ProjectRepo, &prev, &j.TimelineMarkdown, &links, &j.LeaseExpiryCount, &j.Category, &j.SkipReason,
		&j.PostError, &j.PostedReply, &j.PostedMessageID, &posted, &created, &updated, &finished, &pur)
	if err != nil {
		return nil, err
	}
	j.CanPost = canPost != 0
	if prev.Valid {
		id := domain.JobID(prev.Int64)
		j.PreviousJobID = &id
	}
	j.PostedAt = store.FromMsNull(posted)
	j.FinishedAt = store.FromMsNull(finished)
	j.PurgedAt = store.FromMsNull(pur)
	j.CreatedAt = store.FromMs(created)
	j.UpdatedAt = store.FromMs(updated)
	j.Links = []string{}
	if err := json.Unmarshal([]byte(links), &j.Links); err != nil {
		return nil, fmt.Errorf("job %d links: %w", j.ID, err)
	}
	return &j, nil
}

func (s *Service) intakeJob(ctx context.Context, id domain.JobID) (domain.Job, error) {
	j, err := scanIntakeJob(s.store.DB.QueryRowContext(ctx, `SELECT `+intakeJobColumns+` FROM jobs WHERE id = ?`, int64(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, NotFound("job %d not found", id)
	}
	if err != nil {
		return domain.Job{}, err
	}
	return *j, nil
}

func (s *Service) latestJobBy(ctx context.Context, channelID, mentionerID string) (*domain.Job, error) {
	j, err := scanIntakeJob(s.store.DB.QueryRowContext(ctx,
		`SELECT `+intakeJobColumns+` FROM jobs WHERE channel_id = ? AND mentioner_id = ? ORDER BY id DESC LIMIT 1`,
		channelID, mentionerID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

func (s *Service) messageSeen(ctx context.Context, messageID string) (bool, error) {
	var one int
	err := s.store.DB.QueryRowContext(ctx, `SELECT 1 FROM seen_messages WHERE message_id = ?`, messageID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) mappingByChannel(ctx context.Context, channelID string) (*domain.ChannelMapping, error) {
	if channelID == "" {
		return nil, nil
	}
	var (
		m       domain.ChannelMapping
		created int64
	)
	err := s.store.DB.QueryRowContext(ctx,
		`SELECT id, guild_id, channel_id, channel_name, repo, created_at FROM channel_mappings WHERE channel_id = ?`,
		channelID).Scan(&m.ID, &m.GuildID, &m.ChannelID, &m.ChannelName, &m.Repo, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.CreatedAt = store.FromMs(created)
	return &m, nil
}

func (s *Service) insertJob(ctx context.Context, b Bundle, state domain.JobState) (domain.JobID, error) {
	now := s.clock.Now()
	links, err := json.Marshal(append([]string{}, b.Links...))
	if err != nil {
		return 0, err
	}
	var prev any
	if b.PreviousJobID != nil {
		prev = int64(*b.PreviousJobID)
	}
	url := b.Source.URL
	if url == "" {
		url = domain.MessageURL(b.Source.GuildID, b.Source.ChannelID, b.Source.MessageID)
	}
	var id domain.JobID
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO jobs (state, source_kind, guild_id, channel_id, channel_name,
			channel_kind, message_id, source_url, can_post, mentioner_id, mentioner_name, project_repo,
			previous_job_id, timeline_markdown, links_json, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			string(state), string(b.Source.Kind), b.Source.GuildID, b.Source.ChannelID, b.Source.ChannelName,
			string(b.Source.ChannelKind), b.Source.MessageID, url, intakeBool(b.CanPost), b.Mentioner.ID,
			b.Mentioner.Name, b.ProjectRepo, prev, b.TimelineMarkdown, string(links), store.Ms(now), store.Ms(now))
		if err != nil {
			return err
		}
		n, err := res.LastInsertId()
		if err != nil {
			return err
		}
		id = domain.JobID(n)
		if err := s.saveAttachments(ctx, tx, id, nil, b.Attachments); err != nil {
			return err
		}
		if err := s.markSeen(ctx, tx, id, append([]string{b.Source.MessageID}, b.MessageIDs...)); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, now, domain.DiscordActor, domain.AuditActionJobCreated,
			"job:"+id.String(), fmt.Sprintf("%s from %s in %s", b.Source.Kind, b.Mentioner.Name, b.Source.ChannelName))
	})
	if err != nil {
		if id != 0 {
			_ = os.RemoveAll(filepath.Join(s.store.DataDir, "attachments", id.String()))
		}
		return 0, err
	}
	return id, nil
}

func (s *Service) insertUpdate(ctx context.Context, jobID domain.JobID, f FollowUp) error {
	now := s.clock.Now()
	at := f.At
	if at.IsZero() {
		at = now
	}
	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		var state domain.JobState
		err := tx.QueryRowContext(ctx, `SELECT state FROM jobs WHERE id = ?`, int64(jobID)).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("job %d not found", jobID)
		}
		if err != nil {
			return err
		}
		if !state.AcceptsFollowUp() {
			return Conflict("job %d is %s and no longer takes follow-ups", jobID, state)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO job_updates (job_id, message_id, author_id, author_name, at, markdown)
			VALUES (?,?,?,?,?,?)`, int64(jobID), f.MessageID, f.Author.ID, f.Author.Name, store.Ms(at), f.Markdown)
		if err != nil {
			return err
		}
		updateID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := s.saveAttachments(ctx, tx, jobID, &updateID, f.Attachments); err != nil {
			return err
		}
		if err := s.markSeen(ctx, tx, jobID, []string{f.MessageID}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE jobs SET updated_at = ? WHERE id = ?`, store.Ms(now), int64(jobID))
		return err
	})
	if err != nil {
		return fmt.Errorf("append update: %w", err)
	}
	return nil
}

func (s *Service) markSeen(ctx context.Context, tx *sql.Tx, jobID domain.JobID, ids []string) error {
	now := store.Ms(s.clock.Now())
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO seen_messages (message_id, job_id, created_at) VALUES (?,?,?)`,
			id, int64(jobID), now); err != nil {
			return err
		}
	}
	return nil
}

// saveAttachments writes the bytes under DATA_DIR/attachments/<job id>/ and
// inserts the rows. Files of a rolled-back transaction are removed by the caller
// (job creation) or are harmless orphans inside the job's own directory.
func (s *Service) saveAttachments(ctx context.Context, tx *sql.Tx, jobID domain.JobID, updateID *int64, atts []NewAttachment) error {
	if len(atts) == 0 {
		return nil
	}
	dir := filepath.Join("attachments", jobID.String())
	if err := os.MkdirAll(filepath.Join(s.store.DataDir, dir), 0o750); err != nil {
		return err
	}
	var upd any
	if updateID != nil {
		upd = *updateID
	}
	now := store.Ms(s.clock.Now())
	for _, a := range atts {
		displayName := filepath.Base(strings.ReplaceAll(a.Filename, "\\", "/"))
		name := intakeSafeFilename(a.Filename)
		rel := filepath.Join(dir, fmt.Sprintf("%d-%s", intakeAttachmentSeq.Add(1), name))
		if err := os.WriteFile(filepath.Join(s.store.DataDir, rel), a.Data, 0o640); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO attachments (job_id, update_id, filename, content_type, size, path, created_at)
			VALUES (?,?,?,?,?,?,?)`, int64(jobID), upd, displayName, a.ContentType, len(a.Data), rel, now); err != nil {
			return err
		}
	}
	return nil
}

var intakeAttachmentSeq atomic.Int64

func intakeSafeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return "file"
	}
	return out
}

func intakeBool(b bool) int {
	if b {
		return 1
	}
	return 0
}
