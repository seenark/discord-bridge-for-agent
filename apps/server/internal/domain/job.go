// Package domain holds Relay's core vocabulary (see GLOSSARY.md): jobs and
// their state machine, settings, categories, API keys and the Discord shapes
// the Core depends on. It imports nothing from the rest of the module.
package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// JobID is the database id of a job, also the number the owner sees.
type JobID int64

func (id JobID) String() string { return strconv.FormatInt(int64(id), 10) }

// LeaseID is the opaque token an agent presents on every write.
type LeaseID string

type SourceKind string

const (
	SourceKindMention     SourceKind = "mention"
	SourceKindSendToAgent SourceKind = "send_to_agent"
)

type ChannelKind string

const (
	ChannelKindGuild ChannelKind = "guild"
	ChannelKindDM    ChannelKind = "dm" // DMs and group DMs
)

// User is a Discord user as Relay shows them: stable id, display name.
type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// JobSource says where a job came from.
type JobSource struct {
	Kind        SourceKind  `json:"kind"`
	GuildID     string      `json:"guild_id"` // empty for DMs
	ChannelID   string      `json:"channel_id"`
	ChannelName string      `json:"channel_name"` // "#backend", or a label for DMs
	ChannelKind ChannelKind `json:"channel_kind"`
	MessageID   string      `json:"message_id"`
	// URL is a Discord jump link to the message.
	URL string `json:"url"`
}

// MessageURL builds the jump link for a message. guildID is empty in DMs.
func MessageURL(guildID, channelID, messageID string) string {
	if guildID == "" {
		guildID = "@me"
	}
	return fmt.Sprintf("https://discord.com/channels/%s/%s/%s", guildID, channelID, messageID)
}

// Lease is a live claim an agent holds on a job.
type Lease struct {
	ID        LeaseID   `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Job is one unit of agent work created from a bundle.
type Job struct {
	ID    JobID    `json:"id"`
	State JobState `json:"state"`

	Source    JobSource `json:"source"`
	Mentioner User      `json:"mentioner"`
	// CanPost is false when Relay cannot post where the message came from
	// (the owner copies the reply by hand instead).
	CanPost bool `json:"can_post"`

	// ProjectRepo is "owner/repo"; empty while awaiting_project.
	ProjectRepo   string `json:"project_repo"`
	PreviousJobID *JobID `json:"previous_job_id"`

	TimelineMarkdown string   `json:"timeline_markdown"`
	Links            []string `json:"links"`

	Lease            *Lease `json:"lease"` // nil unless claimed
	LeaseExpiryCount int    `json:"lease_expiry_count"`

	// Category is set by submit_result or skip_job.
	Category string `json:"category"`
	// SkipReason is the agent's reason (skipped) or "closed by owner".
	SkipReason string `json:"skip_reason"`

	// PostError is the last failed post; the job stays awaiting_approval.
	PostError       string     `json:"post_error"`
	PostedReply     string     `json:"posted_reply"`
	PostedMessageID string     `json:"posted_message_id"`
	PostedAt        *time.Time `json:"posted_at"`

	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// PurgedAt is set by the retention purge once timeline and files are gone.
	PurgedAt *time.Time `json:"purged_at"`
}

// AttachmentID is shown to agents as "att_<n>".
type AttachmentID int64

func (id AttachmentID) String() string { return "att_" + strconv.FormatInt(int64(id), 10) }

// ParseAttachmentID accepts "att_<n>".
func ParseAttachmentID(s string) (AttachmentID, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(s, "att_"), 10, 64)
	if err != nil || !strings.HasPrefix(s, "att_") || n <= 0 {
		return 0, fmt.Errorf("invalid attachment id %q", s)
	}
	return AttachmentID(n), nil
}

// Attachment is an image saved with a job. The bytes live in a file under
// DATA_DIR referenced by Path (relative to DATA_DIR).
type Attachment struct {
	ID          AttachmentID `json:"id"`
	JobID       JobID        `json:"job_id"`
	UpdateID    *int64       `json:"update_id"` // set when it came with a follow-up
	Filename    string       `json:"filename"`
	ContentType string       `json:"content_type"`
	Size        int64        `json:"size"`
	Path        string       `json:"-"`
	CreatedAt   time.Time    `json:"created_at"`
}

// JobUpdate is a follow-up message appended to an open job.
type JobUpdate struct {
	ID        int64     `json:"id"`
	JobID     JobID     `json:"job_id"`
	MessageID string    `json:"message_id"`
	Author    User      `json:"author"`
	At        time.Time `json:"at"`
	Markdown  string    `json:"markdown"`
}

type ArtifactKind string

const (
	ArtifactKindBranch ArtifactKind = "branch"
	ArtifactKindPR     ArtifactKind = "pr"
	ArtifactKindCommit ArtifactKind = "commit"
	ArtifactKindLink   ArtifactKind = "link"
)

func (k ArtifactKind) Valid() bool {
	switch k {
	case ArtifactKindBranch, ArtifactKindPR, ArtifactKindCommit, ArtifactKindLink:
		return true
	}
	return false
}

type Artifact struct {
	Kind  ArtifactKind `json:"kind"`
	URL   string       `json:"url,omitempty"`
	Label string       `json:"label"`
}

// Result is what the agent submits when it finishes a job.
type Result struct {
	JobID      JobID      `json:"job_id"`
	Category   string     `json:"category"`
	Confidence float64    `json:"confidence"` // 0..1
	Summary    string     `json:"summary"`
	Artifacts  []Artifact `json:"artifacts"`
	DraftReply string     `json:"draft_reply"`
	// ApprovedReply is the owner's edited text once approval was attempted.
	ApprovedReply string    `json:"approved_reply"`
	CreatedAt     time.Time `json:"created_at"`
}

// DecisionRequest is a question with options the agent puts to the owner.
type DecisionRequest struct {
	ID         int64      `json:"id"`
	JobID      JobID      `json:"job_id"`
	Question   string     `json:"question"`
	Options    []string   `json:"options"`
	Answer     *string    `json:"answer"` // nil until the owner answers
	AnsweredAt *time.Time `json:"answered_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// MaxReplyLength is Discord's message limit; drafts are capped to it.
const MaxReplyLength = 2000
