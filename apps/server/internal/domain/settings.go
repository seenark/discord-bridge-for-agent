package domain

import "time"

// Settings are the runtime knobs the owner edits in the web app (ADR 0004).
// Durations are whole seconds on the wire and in SQLite.
type Settings struct {
	DebounceSeconds        int  `json:"debounce_seconds"`
	TypingExtensionSeconds int  `json:"typing_extension_seconds"`
	DebounceHardCapSeconds int  `json:"debounce_hard_cap_seconds"`
	FollowUpWindowSeconds  int  `json:"follow_up_window_seconds"`
	LeaseSeconds           int  `json:"lease_seconds"`
	TimelineSize           int  `json:"timeline_size"`
	RetentionDays          int  `json:"retention_days"`
	Paused                 bool `json:"paused"`
}

// DefaultSettings are the spec defaults.
func DefaultSettings() Settings {
	return Settings{
		DebounceSeconds:        60,
		TypingExtensionSeconds: 10,
		DebounceHardCapSeconds: 5 * 60,
		FollowUpWindowSeconds:  10 * 60,
		LeaseSeconds:           30 * 60,
		TimelineSize:           50,
		RetentionDays:          30,
		Paused:                 false,
	}
}

func (s Settings) Debounce() time.Duration { return time.Duration(s.DebounceSeconds) * time.Second }
func (s Settings) TypingExtension() time.Duration {
	return time.Duration(s.TypingExtensionSeconds) * time.Second
}
func (s Settings) DebounceHardCap() time.Duration {
	return time.Duration(s.DebounceHardCapSeconds) * time.Second
}
func (s Settings) FollowUpWindow() time.Duration {
	return time.Duration(s.FollowUpWindowSeconds) * time.Second
}
func (s Settings) Lease() time.Duration     { return time.Duration(s.LeaseSeconds) * time.Second }
func (s Settings) Retention() time.Duration { return time.Duration(s.RetentionDays) * 24 * time.Hour }

// Validate returns a human-readable problem, or "" when the values are usable.
func (s Settings) Validate() string {
	switch {
	case s.DebounceSeconds < 1:
		return "debounce must be at least 1 second"
	case s.TypingExtensionSeconds < 1:
		return "typing extension must be at least 1 second"
	case s.DebounceHardCapSeconds < s.DebounceSeconds:
		return "debounce hard cap must be at least the debounce"
	case s.FollowUpWindowSeconds < 0:
		return "follow-up window cannot be negative"
	case s.LeaseSeconds < 60:
		return "lease must be at least 60 seconds"
	case s.TimelineSize < 1 || s.TimelineSize > 100:
		return "timeline size must be between 1 and 100"
	case s.RetentionDays < 1:
		return "retention must be at least 1 day"
	}
	return ""
}

// ChannelMapping links a Discord channel to the repository the agent opens.
// Threads and forum posts resolve through their parent channel's mapping.
type ChannelMapping struct {
	ID          int64     `json:"id"`
	GuildID     string    `json:"guild_id"`
	ChannelID   string    `json:"channel_id"`
	ChannelName string    `json:"channel_name"` // owner-typed label
	Repo        string    `json:"repo"`         // "owner/repo"
	CreatedAt   time.Time `json:"created_at"`
}

// Category is a kind of job with the playbook the agent follows.
type Category struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Playbook    string `json:"playbook"` // Markdown, without the shared rules
	SortOrder   int    `json:"sort_order"`
}
