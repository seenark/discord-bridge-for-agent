package discordside

import (
	"context"
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// Adapter implements core.Discord with discordgo.
//
// OWNER: Discord agent. Every method is a stub.
type Adapter struct {
	session *discordgo.Session
	ownerID string
}

var _ core.Discord = (*Adapter)(nil)

// NewAdapter prepares a discordgo session; it does not connect.
func NewAdapter(cfg config.Config) (*Adapter, error) {
	s, err := discordgo.New("Bot " + cfg.DiscordBotToken)
	if err != nil {
		return nil, fmt.Errorf("discordgo: %w", err)
	}
	return &Adapter{session: s, ownerID: cfg.OwnerDiscordID}, nil
}

func (a *Adapter) FetchChannel(context.Context, string) (domain.DiscordChannel, error) {
	return domain.DiscordChannel{}, core.ErrNotImplemented
}
func (a *Adapter) FetchChannelMessages(context.Context, string, int, string) ([]domain.DiscordMessage, error) {
	return nil, core.ErrNotImplemented
}
func (a *Adapter) FetchMessage(context.Context, string, string) (domain.DiscordMessage, error) {
	return domain.DiscordMessage{}, core.ErrNotImplemented
}
func (a *Adapter) OwnerRoleIDs(context.Context, string) ([]string, error) {
	return nil, core.ErrNotImplemented
}
func (a *Adapter) DownloadAttachment(context.Context, string) (core.Download, error) {
	return core.Download{}, core.ErrNotImplemented
}
func (a *Adapter) CanPostIn(context.Context, string) bool { return false }
func (a *Adapter) PostReply(context.Context, string, string, string) (string, error) {
	return "", core.ErrNotImplemented
}
func (a *Adapter) DMOwner(context.Context, string) error { return core.ErrNotImplemented }
func (a *Adapter) RespondEphemeral(context.Context, domain.InteractionRef, string) error {
	return core.ErrNotImplemented
}
