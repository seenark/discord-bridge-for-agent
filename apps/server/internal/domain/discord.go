package domain

import "time"

// The shapes below are what Core sees of Discord. The Discord side maps
// discordgo types to these; tests script them directly.

type DiscordAuthor struct {
	ID   string `json:"id"`
	Name string `json:"name"` // display name (nick > global name > username)
	Bot  bool   `json:"bot"`
}

type DiscordAttachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

type DiscordEmbed struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// DiscordMessage is a message as fetched from the gateway or REST.
type DiscordMessage struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id"`
	GuildID   string `json:"guild_id"` // empty in DMs
	Author    DiscordAuthor
	Content   string     `json:"content"`
	Timestamp time.Time  `json:"timestamp"`
	EditedAt  *time.Time `json:"edited_at"`

	MentionUserIDs  []string `json:"mention_user_ids"`
	MentionRoleIDs  []string `json:"mention_role_ids"`
	MentionEveryone bool     `json:"mention_everyone"` // @everyone or @here

	// ReferencedMessageID is the message this one replies to, if any.
	ReferencedMessageID string `json:"referenced_message_id"`

	Attachments []DiscordAttachment `json:"attachments"`
	Embeds      []DiscordEmbed      `json:"embeds"`
}

// DiscordChannel is the channel metadata Intake needs.
type DiscordChannel struct {
	ID      string      `json:"id"`
	GuildID string      `json:"guild_id"`
	Name    string      `json:"name"`
	Kind    ChannelKind `json:"kind"`
	// ParentID is set for threads and forum posts; mappings resolve through it.
	ParentID string `json:"parent_id"`
}

// InteractionRef lets the Discord side answer one interaction (slash command
// or the Send to Agent message command) within Discord's 3 second window.
type InteractionRef struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}
