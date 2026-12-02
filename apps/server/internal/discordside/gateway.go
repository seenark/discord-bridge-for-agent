package discordside

import (
	"context"
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// SendToAgentCommandName is the message command's name in the Apps menu.
const SendToAgentCommandName = "Send to Agent"

// run opens the gateway session, wires events to side and blocks until ctx is
// done. discordgo reconnects by itself.
func (a *Adapter) run(ctx context.Context, side *Side) error {
	sess := a.session
	sess.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages |
		discordgo.IntentMessageContent | discordgo.IntentsGuildMessageTyping

	log := side.d.Log
	handle := func(ev Event) {
		if err := side.HandleEvent(ctx, ev); err != nil {
			log.Error("handle discord event", "event", fmt.Sprintf("%T", ev), "err", err)
		}
	}

	sess.AddHandler(func(_ *discordgo.Session, r *discordgo.Ready) {
		log.Info("discord gateway ready", "user", r.User.Username, "guilds", len(r.Guilds))
		if err := a.registerGlobalCommands(ctx, r.Application.ID); err != nil {
			log.Error("register global commands", "err", err)
		}
	})
	// GuildCreate fires for every guild at startup and when the bot joins one,
	// so it covers "each guild on Ready" and later installs.
	sess.AddHandler(func(_ *discordgo.Session, g *discordgo.GuildCreate) {
		if !side.markGuildRegistered(g.ID) {
			return
		}
		if err := a.registerGuildCommands(ctx, g.ID); err != nil {
			log.Error("register guild commands", "guild", g.ID, "err", err)
		}
	})
	sess.AddHandler(func(_ *discordgo.Session, m *discordgo.MessageCreate) {
		if m.Type != discordgo.MessageTypeDefault && m.Type != discordgo.MessageTypeReply {
			return
		}
		handle(MessageCreate{Message: messageFromDiscordgo(m.Message)})
	})
	sess.AddHandler(func(_ *discordgo.Session, t *discordgo.TypingStart) {
		handle(TypingStart{ChannelID: t.ChannelID, GuildID: t.GuildID, UserID: t.UserID})
	})
	sess.AddHandler(func(_ *discordgo.Session, i *discordgo.InteractionCreate) {
		a.onInteraction(ctx, i.Interaction, handle)
	})

	if err := sess.Open(); err != nil {
		return fmt.Errorf("open discord gateway: %w", err)
	}
	<-ctx.Done()
	return sess.Close()
}

func (s *Side) markGuildRegistered(guildID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.registry[guildID] {
		return false
	}
	s.registry[guildID] = true
	return true
}

func (a *Adapter) registerGlobalCommands(ctx context.Context, appID string) error {
	if a.appID == "" {
		a.appID = appID
	}
	installs := []discordgo.ApplicationIntegrationType{
		discordgo.ApplicationIntegrationGuildInstall, discordgo.ApplicationIntegrationUserInstall,
	}
	contexts := []discordgo.InteractionContextType{
		discordgo.InteractionContextGuild, discordgo.InteractionContextBotDM, discordgo.InteractionContextPrivateChannel,
	}
	_, err := a.session.ApplicationCommandBulkOverwrite(a.applicationID(), "", []*discordgo.ApplicationCommand{{
		Name:             SendToAgentCommandName,
		Type:             discordgo.MessageApplicationCommand,
		IntegrationTypes: &installs,
		Contexts:         &contexts,
	}}, discordgo.WithContext(ctx))
	return err
}

func (a *Adapter) registerGuildCommands(ctx context.Context, guildID string) error {
	_, err := a.session.ApplicationCommandBulkOverwrite(a.applicationID(), guildID, []*discordgo.ApplicationCommand{
		{Name: "pause", Type: discordgo.ChatApplicationCommand, Description: "Pause or resume Relay (owner only)"},
		{Name: "status", Type: discordgo.ChatApplicationCommand, Description: "Show Relay's pending counts (owner only)"},
	}, discordgo.WithContext(ctx))
	return err
}

// onInteraction acknowledges within Discord's 3 second limit with a deferred
// ephemeral response, then lets the side do the work; RespondEphemeral edits
// the deferred response.
func (a *Adapter) onInteraction(ctx context.Context, i *discordgo.Interaction, handle func(Event)) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	ev := InteractionCreate{Ref: domain.InteractionRef{ID: i.ID, Token: i.Token}}
	switch {
	case data.CommandType == discordgo.MessageApplicationCommand && data.Name == SendToAgentCommandName:
		ev.Kind = InteractionSendToAgent
	case data.Name == "pause":
		ev.Kind = InteractionPause
	case data.Name == "status":
		ev.Kind = InteractionStatus
	default:
		return
	}
	if i.Member != nil && i.Member.User != nil {
		ev.UserID = i.Member.User.ID
	} else if i.User != nil {
		ev.UserID = i.User.ID
	}

	err := a.session.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
	}, discordgo.WithContext(ctx))
	if err != nil {
		return // cannot answer; the token is unusable
	}
	a.deferred.Store(i.ID, struct{}{})

	if ev.Kind == InteractionSendToAgent && ev.UserID != "" {
		msg := data.Resolved.Messages[data.TargetID]
		if msg == nil {
			handle(ev)
			return
		}
		dm := messageFromDiscordgo(msg)
		if dm.GuildID == "" {
			dm.GuildID = i.GuildID
		}
		if dm.ChannelID == "" {
			dm.ChannelID = i.ChannelID
		}
		ev.Target = &dm
		ev.Channel = a.interactionChannel(ctx, i)
	}
	handle(ev)
}

// interactionChannel describes where the command was used. Servers where the
// bot is not installed cannot be fetched, so the interaction's ids stand in.
func (a *Adapter) interactionChannel(ctx context.Context, i *discordgo.Interaction) domain.DiscordChannel {
	if i.GuildID != "" {
		if ch, err := a.FetchChannel(ctx, i.ChannelID); err == nil {
			return ch
		}
	}
	kind := domain.ChannelKindDM
	if i.GuildID != "" {
		kind = domain.ChannelKindGuild
	}
	return domain.DiscordChannel{ID: i.ChannelID, GuildID: i.GuildID, Kind: kind}
}
