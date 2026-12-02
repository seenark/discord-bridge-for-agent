// Package api holds the request and response types of the two public
// surfaces: the owner JSON API (/api, used by the SPA) and the MCP tools
// (/mcp, used by agents). TypeScript types are generated from this package
// with tygo (`mise run gen`); never edit apps/web/src/lib/api-types.gen.ts.
//
// Wire conventions: snake_case JSON, timestamps are RFC 3339 strings, ids of
// Discord objects are strings, errors are ErrorResponse with a 4xx/5xx status.
package api

import (
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// ErrorResponse is the body of every non-2xx owner API response.
type ErrorResponse struct {
	Error string `json:"error"`
}

// OKResponse is returned by actions with nothing to report.
type OKResponse struct {
	OK bool `json:"ok"`
}

// ---- Auth -------------------------------------------------------------

// MeResponse is GET /api/auth/me and POST /api/auth/dev-login. The SPA keeps
// csrf_token in memory and sends it as X-CSRF-Token on every non-GET call.
type MeResponse struct {
	Owner          domain.User `json:"owner"`
	CSRFToken      string      `json:"csrf_token"`
	Dev            bool        `json:"dev"`             // RELAY_DEV=1: dev-login exists
	DiscordEnabled bool        `json:"discord_enabled"` // false when the Discord side is not running
}

// ---- Jobs -------------------------------------------------------------

// JobSummary is one row of the Pending and History lists.
type JobSummary struct {
	ID            domain.JobID     `json:"id"`
	State         domain.JobState  `json:"state"`
	Source        domain.JobSource `json:"source"`
	Mentioner     domain.User      `json:"mentioner"`
	ProjectRepo   string           `json:"project_repo"`
	PreviousJobID *domain.JobID    `json:"previous_job_id"`
	Category      string           `json:"category"`
	Summary       string           `json:"summary"` // from the result; empty before submit_result
	Confidence    *float64         `json:"confidence"`
	// Artifacts come from the result; empty before submit_result.
	Artifacts  []domain.Artifact `json:"artifacts"`
	SkipReason string            `json:"skip_reason"`
	PostError  string            `json:"post_error"`
	// Question is the open decision request's question, when state is needs_decision.
	Question  string    `json:"question"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// JobListRequest is the query string of GET /api/jobs.
type JobListRequest struct {
	// State is a comma-separated filter; empty means every state (History).
	// Pending page: awaiting_approval,needs_decision,stalled,awaiting_project.
	State    string `json:"state" form:"state"`
	Limit    int    `json:"limit" form:"limit"`         // default 50, max 200
	BeforeID int64  `json:"before_id" form:"before_id"` // cursor: only ids below this
}

// JobListResponse lists jobs newest first (id descending).
type JobListResponse struct {
	Jobs         []JobSummary `json:"jobs"`
	NextBeforeID *int64       `json:"next_before_id"` // null on the last page
}

// StatusResponse feeds the nav badges and mirrors Discord's /status.
type StatusResponse struct {
	AwaitingProject  int  `json:"awaiting_project"`
	AwaitingApproval int  `json:"awaiting_approval"`
	NeedsDecision    int  `json:"needs_decision"`
	Stalled          int  `json:"stalled"`
	Paused           bool `json:"paused"`
}

// AttachmentView is an attachment as the owner sees it. Fetch the bytes from
// GET /api/jobs/:id/attachments/:attachment_id (the id is the numeric part).
type AttachmentView struct {
	ID          string `json:"id"` // "att_1"
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	URL         string `json:"url"` // relative: /api/jobs/123/attachments/1
	// UpdateID is set when the attachment arrived with a follow-up.
	UpdateID *int64 `json:"update_id"`
}

type UpdateView struct {
	ID       int64       `json:"id"`
	At       time.Time   `json:"at"`
	Author   domain.User `json:"author"`
	Markdown string      `json:"markdown"`
}

type DecisionView struct {
	ID         int64      `json:"id"`
	Question   string     `json:"question"`
	Options    []string   `json:"options"`
	Answer     *string    `json:"answer"`
	AnsweredAt *time.Time `json:"answered_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type ResultView struct {
	Category   string            `json:"category"`
	Confidence float64           `json:"confidence"`
	Summary    string            `json:"summary"`
	Artifacts  []domain.Artifact `json:"artifacts"`
	DraftReply string            `json:"draft_reply"`
	// ApprovedReply is the owner's last edited text once approval was attempted; empty before that.
	ApprovedReply string    `json:"approved_reply"`
	CreatedAt     time.Time `json:"created_at"`
}

// JobDetail is GET /api/jobs/:id and the response of every job action.
// Lease ids are never included.
type JobDetail struct {
	JobSummary       `json:",inline" tstype:",extends"`
	CanPost          bool             `json:"can_post"` // false: show copy instead of post
	TimelineMarkdown string           `json:"timeline_markdown"`
	Links            []string         `json:"links"`
	Updates          []UpdateView     `json:"updates"`
	Attachments      []AttachmentView `json:"attachments"`
	Decisions        []DecisionView   `json:"decisions"`
	Result           *ResultView      `json:"result"`
	PostedReply      string           `json:"posted_reply"`
	PostedAt         *time.Time       `json:"posted_at"`
	LeaseExpiresAt   *time.Time       `json:"lease_expires_at"` // while claimed
	// Purged is true once retention removed the timeline, updates and files.
	Purged bool `json:"purged"`
}

// ApproveJobRequest is POST /api/jobs/:id/approve. Text is the (possibly
// edited) reply, at most 2000 characters. A failed Discord post is a 200
// whose JobDetail still has state awaiting_approval and post_error set.
type ApproveJobRequest struct {
	Text string `json:"text"`
}

// AnswerDecisionRequest is POST /api/jobs/:id/answer.
type AnswerDecisionRequest struct {
	Answer string `json:"answer"` // an option verbatim or free text
}

// SetProjectRequest is POST /api/jobs/:id/project.
type SetProjectRequest struct {
	Repo string `json:"repo"` // "owner/repo"
}

// ---- Settings ---------------------------------------------------------

// SettingsResponse and UpdateSettingsRequest are the same shape:
// GET/PUT /api/settings. Changes apply immediately.
type SettingsResponse = domain.Settings
type UpdateSettingsRequest = domain.Settings

// MappingRequest is the body of POST /api/mappings and PUT /api/mappings/:id.
type MappingRequest struct {
	GuildID     string `json:"guild_id"`
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Repo        string `json:"repo"` // "owner/repo"
}

type MappingListResponse struct {
	Mappings []domain.ChannelMapping `json:"mappings"`
}

// CategoryRequest is the body of POST /api/categories and PUT /api/categories/:name.
type CategoryRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Playbook    string `json:"playbook"`
	SortOrder   int    `json:"sort_order"`
}

type CategoryListResponse struct {
	Categories []domain.Category `json:"categories"`
}

// ExportDocument is GET /api/export and the body of POST /api/import.
type ExportDocument struct {
	Version    int               `json:"version"` // 1
	Settings   domain.Settings   `json:"settings"`
	Mappings   []MappingRequest  `json:"mappings"`
	Categories []CategoryRequest `json:"categories"`
}

type ImportResponse struct {
	Mappings   int `json:"mappings"`
	Categories int `json:"categories"`
}

// ---- API keys ---------------------------------------------------------

// KeyView is an API key as the owner sees it. The secret and its hash are
// never included.
type KeyView struct {
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	Prefix     string         `json:"prefix"`
	Scopes     []domain.Scope `json:"scopes"`
	ExpiresAt  time.Time      `json:"expires_at"`
	RevokedAt  *time.Time     `json:"revoked_at"`
	LastUsedAt *time.Time     `json:"last_used_at"`
	LastUsedIP string         `json:"last_used_ip"`
	KnownIPs   []string       `json:"known_ips"`
	CreatedAt  time.Time      `json:"created_at"`
}

type KeyListResponse struct {
	Keys []KeyView `json:"keys"`
}

// CreateKeyRequest is POST /api/keys.
type CreateKeyRequest struct {
	Name          string         `json:"name"`
	Scopes        []domain.Scope `json:"scopes"`
	ExpiresInDays int            `json:"expires_in_days"` // 0 = default 90
}

// CreateKeyResponse carries the plaintext key exactly once.
type CreateKeyResponse struct {
	Key  string  `json:"key"`
	Info KeyView `json:"info"`
}

// ---- Audit log --------------------------------------------------------

// AuditListRequest is the query string of GET /api/audit.
type AuditListRequest struct {
	Limit    int   `json:"limit" form:"limit"`         // default 50, max 200
	BeforeID int64 `json:"before_id" form:"before_id"` // cursor
}

type AuditListResponse struct {
	Entries      []domain.AuditEntry `json:"entries"`
	NextBeforeID *int64              `json:"next_before_id"`
}

// ---- Cookies and headers ------------------------------------------------

const (
	// SessionCookieName holds the random session id (HttpOnly, SameSite=Lax,
	// Secure outside dev mode, 30-day sliding expiry).
	SessionCookieName = "relay_session"
	// OAuthStateCookieName holds the OAuth state between login and callback.
	OAuthStateCookieName = "relay_oauth_state"
	// CSRFHeader carries the per-session token on every non-GET /api request.
	CSRFHeader = "X-CSRF-Token"
)
