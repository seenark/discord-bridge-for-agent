package core

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// Download is a fetched attachment.
type Download struct {
	ContentType string
	Data        []byte
}

// Discord is the port Core depends on (docs/specs/relay.md, "Shape"). The
// Discord side implements it with discordgo (discordside.Adapter); tests use
// testkit.FakeDiscord. Every method returns ErrDiscordUnavailable-wrapped
// errors when Discord cannot be reached.
type Discord interface {
	// FetchChannel returns channel metadata, including the parent of threads.
	FetchChannel(ctx context.Context, channelID string) (domain.DiscordChannel, error)

	// FetchChannelMessages returns up to limit messages of the channel in
	// chronological order (oldest first), the latest ones, or the latest ones
	// strictly before beforeID when it is not empty. Reflects edits.
	FetchChannelMessages(ctx context.Context, channelID string, limit int, beforeID string) ([]domain.DiscordMessage, error)

	// FetchMessage returns one message as it is now.
	FetchMessage(ctx context.Context, channelID, messageID string) (domain.DiscordMessage, error)

	// OwnerRoleIDs returns the role ids the owner holds in guildID. The
	// Discord side may cache this briefly.
	OwnerRoleIDs(ctx context.Context, guildID string) ([]string, error)

	// DownloadAttachment fetches the bytes behind a Discord CDN URL.
	DownloadAttachment(ctx context.Context, url string) (Download, error)

	// CanPostIn reports whether the bot can post in the channel (a guild
	// channel it is in). False for DMs and servers without the bot.
	CanPostIn(ctx context.Context, channelID string) bool

	// PostReply posts content in the channel as a reply to replyToMessageID
	// and returns the new message id.
	PostReply(ctx context.Context, channelID, replyToMessageID, content string) (messageID string, err error)

	// DMOwner sends the owner a direct message.
	DMOwner(ctx context.Context, content string) error

	// RespondEphemeral answers an interaction privately (Send to Agent
	// confirmation, /status, refusals).
	RespondEphemeral(ctx context.Context, ref domain.InteractionRef, content string) error
}

// DevDiscord is the port used in dev mode when no bot token is configured.
// Posts and DMs are logged and succeed with synthetic ids so the owner can
// click through the whole approval flow; fetches report Discord unavailable.
type DevDiscord struct {
	Log *slog.Logger
	seq atomic.Int64
}

var _ Discord = (*DevDiscord)(nil)

func (d *DevDiscord) unavailable(what string) error {
	return fmt.Errorf("%s: %w (dev mode, no DISCORD_BOT_TOKEN)", what, ErrDiscordUnavailable)
}

func (d *DevDiscord) FetchChannel(context.Context, string) (domain.DiscordChannel, error) {
	return domain.DiscordChannel{}, d.unavailable("fetch channel")
}
func (d *DevDiscord) FetchChannelMessages(context.Context, string, int, string) ([]domain.DiscordMessage, error) {
	return nil, d.unavailable("fetch messages")
}
func (d *DevDiscord) FetchMessage(context.Context, string, string) (domain.DiscordMessage, error) {
	return domain.DiscordMessage{}, d.unavailable("fetch message")
}
func (d *DevDiscord) OwnerRoleIDs(context.Context, string) ([]string, error) {
	return nil, d.unavailable("owner roles")
}
func (d *DevDiscord) DownloadAttachment(context.Context, string) (Download, error) {
	return Download{}, d.unavailable("download attachment")
}
func (d *DevDiscord) CanPostIn(context.Context, string) bool { return true }

func (d *DevDiscord) PostReply(_ context.Context, channelID, replyTo, content string) (string, error) {
	id := fmt.Sprintf("dev-%d", d.seq.Add(1))
	d.Log.Info("dev discord: post reply", "channel", channelID, "reply_to", replyTo, "message_id", id, "content", content)
	return id, nil
}
func (d *DevDiscord) DMOwner(_ context.Context, content string) error {
	d.Log.Info("dev discord: DM owner", "content", content)
	return nil
}
func (d *DevDiscord) RespondEphemeral(_ context.Context, _ domain.InteractionRef, content string) error {
	d.Log.Info("dev discord: ephemeral response", "content", content)
	return nil
}
