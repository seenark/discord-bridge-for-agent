package domain

import "time"

// ActorKind says who caused an audited action.
type ActorKind string

const (
	ActorKindOwner   ActorKind = "owner"
	ActorKindAgent   ActorKind = "agent"
	ActorKindDiscord ActorKind = "discord"
	ActorKindSystem  ActorKind = "system"
)

// Actor identifies the caller of a Core operation. Name is the API key name
// for agents and empty otherwise.
type Actor struct {
	Kind ActorKind `json:"kind"`
	Name string    `json:"name,omitempty"`
}

var (
	OwnerActor   = Actor{Kind: ActorKindOwner}
	SystemActor  = Actor{Kind: ActorKindSystem}
	DiscordActor = Actor{Kind: ActorKindDiscord}
)

func AgentActor(keyName string) Actor { return Actor{Kind: ActorKindAgent, Name: keyName} }

func (a Actor) String() string {
	if a.Name != "" {
		return string(a.Kind) + ":" + a.Name
	}
	return string(a.Kind)
}

// AuditAction names what happened. Every login, approval, discard, setting
// change and key change is recorded; free text goes in Detail.
type AuditAction string

const (
	AuditActionLogin          AuditAction = "login"
	AuditActionLogout         AuditAction = "logout"
	AuditActionLogoutAll      AuditAction = "logout_all"
	AuditActionLoginRejected  AuditAction = "login_rejected"
	AuditActionApprove        AuditAction = "approve"
	AuditActionPostFailed     AuditAction = "post_failed"
	AuditActionDiscard        AuditAction = "discard"
	AuditActionRetryPost      AuditAction = "retry_post"
	AuditActionAnswerDecision AuditAction = "answer_decision"
	AuditActionSetProject     AuditAction = "set_project"
	AuditActionRequeue        AuditAction = "requeue"
	AuditActionClose          AuditAction = "close"
	AuditActionSettingsUpdate AuditAction = "settings_update"
	AuditActionMappingChange  AuditAction = "mapping_change"
	AuditActionCategoryChange AuditAction = "category_change"
	AuditActionImport         AuditAction = "import"
	AuditActionKeyCreate      AuditAction = "key_create"
	AuditActionKeyRevoke      AuditAction = "key_revoke"
	AuditActionKeyNewIP       AuditAction = "key_new_ip"
	AuditActionPausedIgnore   AuditAction = "paused_ignored" // mention ignored because Relay is paused
	AuditActionPause          AuditAction = "pause"
	AuditActionJobCreated     AuditAction = "job_created"
	AuditActionPurge          AuditAction = "retention_purge"
)

// AuditEntry is one row of the audit log (kept forever).
type AuditEntry struct {
	ID     int64       `json:"id"`
	At     time.Time   `json:"at"`
	Actor  string      `json:"actor"` // Actor.String()
	Action AuditAction `json:"action"`
	Target string      `json:"target"` // e.g. "job:123", "key:4"; may be empty
	Detail string      `json:"detail"`
}
