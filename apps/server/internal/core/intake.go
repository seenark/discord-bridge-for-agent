// Intake: the Core side of the Discord agent's work. The Discord side
// (internal/discordside) calls these; it never touches the store.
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
	"fmt"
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
	if b.Source.ChannelID == "" || b.Source.MessageID == "" || b.Mentioner.ID == "" {
		return domain.Job{}, Invalid("a job needs a source channel, a source message and a mentioner")
	}
	if b.Source.Kind != domain.SourceKindMention && b.Source.Kind != domain.SourceKindSendToAgent {
		return domain.Job{}, Invalid("unknown job source kind %q", b.Source.Kind)
	}
	state := domain.JobStateAwaitingProject
	if b.ProjectRepo != "" {
		next, ok := domain.Next(state, domain.JobEventPickProject)
		if !ok {
			return domain.Job{}, Conflict("a job cannot start with a project from %s", state)
		}
		state = next
	}
	id, err := s.insertJob(ctx, b, state)
	if err != nil {
		return domain.Job{}, fmt.Errorf("create job: %w", err)
	}
	return s.intakeJob(ctx, id)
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
	if f.MessageID == "" {
		return Invalid("a follow-up needs a message id")
	}
	return s.insertUpdate(ctx, jobID, f)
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
	settings, err := s.Settings(ctx)
	if err != nil {
		return FollowUpTarget{}, err
	}
	window := settings.FollowUpWindow()
	if window <= 0 {
		return FollowUpTarget{}, nil
	}
	job, err := s.latestJobBy(ctx, channelID, mentionerID)
	if err != nil || job == nil {
		return FollowUpTarget{}, err
	}
	if s.clock.Now().Sub(job.CreatedAt) > window {
		return FollowUpTarget{}, nil
	}
	if job.State.AcceptsFollowUp() {
		return FollowUpTarget{Open: job}, nil
	}
	return FollowUpTarget{Previous: job}, nil
}

// MessageSeen reports whether a Discord message id already created or was
// appended to a job.
func (s *Service) MessageSeen(ctx context.Context, messageID string) (bool, error) {
	return s.messageSeen(ctx, messageID)
}

// MappingForChannel returns the project mapping for a channel id, or nil
// when the channel has none. The Discord side passes the parent channel id
// for threads and forum posts.
func (s *Service) MappingForChannel(ctx context.Context, channelID string) (*domain.ChannelMapping, error) {
	return s.mappingByChannel(ctx, channelID)
}
