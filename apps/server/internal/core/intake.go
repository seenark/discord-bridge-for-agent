// OWNER: Discord agent. Implement every method in this file, its store
// queries in store_intake.go next to it (package core), and migrations in
// internal/store/migrations/0300-0399. The Discord side (internal/discordside)
// calls these; it never touches the store.
//
// Contract highlights (docs/specs/relay.md, "Intake rules"):
//   - Message ids that created or were appended to a job are recorded in
//     seen_messages; recording is atomic with the job write.
//   - A job starts pending when Bundle.ProjectRepo is set, otherwise
//     awaiting_project.
//   - Attachment bytes are written under DATA_DIR/attachments/<job id>/ and
//     the relative path stored.
package core

import (
	"context"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// NewAttachment is a downloaded attachment ready to be stored.
type NewAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// Bundle is everything collected for one job.
type Bundle struct {
	Source           domain.JobSource
	CanPost          bool
	Mentioner        domain.User
	ProjectRepo      string // empty: the owner picks it later
	TimelineMarkdown string
	Links            []string
	Attachments      []NewAttachment
	PreviousJobID    *domain.JobID
	// MessageIDs are recorded as seen (the mention and any messages the
	// timeline consumed from the mentioner).
	MessageIDs []string
}

// CreateJob stores a new job from a bundle and audits it.
func (s *Service) CreateJob(ctx context.Context, b Bundle) (domain.Job, error) {
	return domain.Job{}, ErrNotImplemented
}

// FollowUp is one more message from the mentioner for an open job.
type FollowUp struct {
	MessageID   string
	Author      domain.User
	At          time.Time
	Markdown    string
	Attachments []NewAttachment
}

// AppendUpdate adds a follow-up to a job in an open state and records the
// message id as seen.
func (s *Service) AppendUpdate(ctx context.Context, jobID domain.JobID, f FollowUp) error {
	return ErrNotImplemented
}

// FollowUpTarget says what to do with a new message from a mentioner who
// already has a recent job in the channel.
type FollowUpTarget struct {
	// Open is set when the latest job from this mentioner in this channel was
	// created within the follow-up window and its state accepts follow-ups:
	// append to it.
	Open *domain.Job
	// Previous is set when a recent job exists but cannot take the message:
	// create a new job linked with PreviousJobID.
	Previous *domain.Job
}

// FindFollowUpTarget looks up the latest job by mentionerID in channelID.
func (s *Service) FindFollowUpTarget(ctx context.Context, channelID, mentionerID string) (FollowUpTarget, error) {
	return FollowUpTarget{}, ErrNotImplemented
}

// MessageSeen reports whether a Discord message id already created or was
// appended to a job.
func (s *Service) MessageSeen(ctx context.Context, messageID string) (bool, error) {
	return false, ErrNotImplemented
}

// MappingForChannel returns the project mapping for a channel id, or nil
// when the channel has none. The Discord side passes the parent channel id
// for threads and forum posts.
func (s *Service) MappingForChannel(ctx context.Context, channelID string) (*domain.ChannelMapping, error) {
	return nil, ErrNotImplemented
}
