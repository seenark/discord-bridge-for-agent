// OWNER: Core agent (jobs + MCP). Implement every method in this file, its
// store queries in store_jobs.go next to it (package core, using s.store.DB /
// s.store.Tx), and migrations in internal/store/migrations/0100-0199.
//
// Contract highlights (docs/specs/relay.md):
//   - State changes go through domain.Next; a missing arrow is ErrConflict.
//   - Every agent write is keyed by lease_id; a lease that is not the job's
//     current live lease returns LeaseInvalid(...).
//   - Lease expiry is swept by StartBackground's ticker and lazily on ClaimJob.
//   - Settings come from s.Settings(ctx); times from s.clock.
package core

import (
	"context"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// AttachmentContent is an attachment's bytes for get_attachment and the owner.
type AttachmentContent struct {
	Filename    string
	ContentType string
	Data        []byte
}

// ---- Agent (MCP) operations -------------------------------------------

// ClaimJob leases the oldest pending job, or returns nil when none waits.
// It first expires overdue leases. Scope: jobs:work.
func (s *Service) ClaimJob(ctx context.Context, actor domain.Actor) (*api.ClaimedJob, error) {
	return nil, ErrNotImplemented
}

// AgentGetJob returns the get_job shape for any job id. Scope: jobs:read.
func (s *Service) AgentGetJob(ctx context.Context, id domain.JobID) (api.AgentJob, error) {
	return api.AgentJob{}, ErrNotImplemented
}

// GetAttachment returns attachment bytes for the agent (get_attachment) and
// for the owner's attachment endpoint. It fails when the job does not own the
// attachment or retention purged it.
func (s *Service) GetAttachment(ctx context.Context, jobID domain.JobID, id domain.AttachmentID) (AttachmentContent, error) {
	return AttachmentContent{}, ErrNotImplemented
}

// ReportProgress extends the lease and returns the new expiry.
func (s *Service) ReportProgress(ctx context.Context, actor domain.Actor, in api.ReportProgressInput) (time.Time, error) {
	return time.Time{}, ErrNotImplemented
}

// RequestDecision moves the job to needs_decision, releases the lease,
// resets the lease-expiry count and DMs the owner.
func (s *Service) RequestDecision(ctx context.Context, actor domain.Actor, in api.RequestDecisionInput) (domain.JobState, error) {
	return "", ErrNotImplemented
}

// SubmitResult stores the result, moves the job to awaiting_approval and DMs
// the owner. in.Category must name an existing category.
func (s *Service) SubmitResult(ctx context.Context, actor domain.Actor, in api.SubmitResultInput) (domain.JobState, error) {
	return "", ErrNotImplemented
}

// SkipJob moves the job to skipped with the reason and DMs the owner.
func (s *Service) SkipJob(ctx context.Context, actor domain.Actor, in api.SkipJobInput) (domain.JobState, error) {
	return "", ErrNotImplemented
}

// ---- Owner operations (called by the Owner API) -----------------------

// ListJobs lists jobs newest first, filtered by state, paged by id.
func (s *Service) ListJobs(ctx context.Context, req api.JobListRequest) (api.JobListResponse, error) {
	return api.JobListResponse{}, ErrNotImplemented
}

// JobStatus counts jobs waiting on the owner (also used by Discord /status).
func (s *Service) JobStatus(ctx context.Context) (api.StatusResponse, error) {
	return api.StatusResponse{}, ErrNotImplemented
}

// GetJobDetail returns the owner's view of one job.
func (s *Service) GetJobDetail(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// ApproveJob posts text (the owner's edit of the draft, at most 2000
// characters) as a reply with the "drafted by an agent, approved by owner"
// subtext line. On success the job becomes done. On a Discord failure the job
// stays awaiting_approval with post_error set, the owner is DMed, and the
// returned detail carries the error (no Go error).
func (s *Service) ApproveJob(ctx context.Context, id domain.JobID, text string) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// RetryPost posts the last approved text again after a failed post.
func (s *Service) RetryPost(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// DiscardJob moves awaiting_approval to discarded.
func (s *Service) DiscardJob(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// AnswerDecision records the owner's answer and moves needs_decision to pending.
func (s *Service) AnswerDecision(ctx context.Context, id domain.JobID, answer string) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// SetProject sets the repository of an awaiting_project job and moves it to pending.
func (s *Service) SetProject(ctx context.Context, id domain.JobID, repo string) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// RequeueJob moves a stalled job to pending and resets its lease-expiry count.
func (s *Service) RequeueJob(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// CloseJob moves a stalled job to skipped.
func (s *Service) CloseJob(ctx context.Context, id domain.JobID) (api.JobDetail, error) {
	return api.JobDetail{}, ErrNotImplemented
}

// ---- Background work ---------------------------------------------------

// SweepLeases expires overdue leases: first expiry returns the job to
// pending, second stalls it and DMs the owner. It returns how many it handled.
func (s *Service) SweepLeases(ctx context.Context) (int, error) {
	return 0, ErrNotImplemented
}

// PurgeRetention clears timeline, updates, decision text and attachment files
// of terminal jobs older than the retention setting, keeping ids, mentioner,
// channel, category, summary, artifacts, posted reply and Discord link.
func (s *Service) PurgeRetention(ctx context.Context) (int, error) {
	return 0, ErrNotImplemented
}

// StartBackground runs the lease-expiry ticker and the daily retention purge
// (via clock.Every so tests can drive them) until ctx is cancelled. cmd/relay
// calls it once at boot. It must not block.
func (s *Service) StartBackground(ctx context.Context) {
	// Stub: the Core agent starts the tickers here.
}

// ---- Notifications ------------------------------------------------------

// NotifyOwner DMs the owner. Failures are logged and returned but must never
// fail the operation that triggered the notification. Job notifications
// (new awaiting_approval, needs_decision, skipped, stalled, post failure)
// include s.cfg.JobURL(id); the Owner API also calls it for new API key IPs.
func (s *Service) NotifyOwner(ctx context.Context, text string) error {
	return ErrNotImplemented
}

// ---- Dev tooling --------------------------------------------------------

// SeedDemo inserts a few demo jobs (one per interesting state, including an
// awaiting_approval with a draft and a needs_decision) so the owner can click
// through the web app in dev mode. `relay seed` calls it.
func (s *Service) SeedDemo(ctx context.Context) error {
	return ErrNotImplemented
}
