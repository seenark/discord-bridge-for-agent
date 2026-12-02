package discordside

import "github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"

// Event is an inbound gateway event. The gateway handler converts discordgo
// events to these and calls Side.HandleEvent; tests construct them directly.
type Event interface{ discordEvent() }

// MessageCreate is a new message in a guild channel or thread.
type MessageCreate struct {
	Message domain.DiscordMessage
}

// TypingStart is a user typing in a channel.
type TypingStart struct {
	ChannelID string
	GuildID   string
	UserID    string
}

// InteractionKind names what the owner invoked.
type InteractionKind string

const (
	InteractionSendToAgent InteractionKind = "send_to_agent" // message command (type 3)
	InteractionPause       InteractionKind = "pause"         // /pause
	InteractionStatus      InteractionKind = "status"        // /status
)

// InteractionCreate is a command invocation.
type InteractionCreate struct {
	Ref     domain.InteractionRef
	Kind    InteractionKind
	UserID  string // who invoked it; only the owner is served
	Channel domain.DiscordChannel
	// Target is the message the Send to Agent command was used on.
	Target *domain.DiscordMessage
}

func (MessageCreate) discordEvent()     {}
func (TypingStart) discordEvent()       {}
func (InteractionCreate) discordEvent() {}
