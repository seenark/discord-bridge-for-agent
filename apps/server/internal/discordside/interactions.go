package discordside

import (
	"context"
	"fmt"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

func (s *Side) onInteraction(ctx context.Context, ev InteractionCreate) error {
	reply := func(text string) error { return s.d.Discord.RespondEphemeral(ctx, ev.Ref, text) }

	if !s.isOwner(ev.UserID) {
		return reply("Only the owner can use this command.")
	}
	switch ev.Kind {
	case InteractionSendToAgent:
		return s.sendToAgent(ctx, ev, reply)
	case InteractionPause:
		return s.togglePause(ctx, reply)
	case InteractionStatus:
		return s.status(ctx, reply)
	default:
		return reply(fmt.Sprintf("Unknown command %q.", ev.Kind))
	}
}

func (s *Side) togglePause(ctx context.Context, reply func(string) error) error {
	cur, err := s.d.Svc.Settings(ctx)
	if err != nil {
		_ = reply("Could not read settings.")
		return err
	}
	next, err := s.d.Svc.SetPaused(ctx, domain.OwnerActor, !cur.Paused)
	if err != nil {
		_ = reply("Could not change the paused flag: " + core.PublicMessage(err))
		return err
	}
	word := "resumed"
	if next.Paused {
		word = "paused"
	}
	if err := s.d.Svc.Audit(ctx, domain.OwnerActor, domain.AuditActionPause, "settings", "Relay "+word+" from Discord"); err != nil {
		s.d.Log.Warn("audit pause failed", "err", err)
	}
	if next.Paused {
		return reply("Relay is paused. New mentions are ignored until you run /pause again.")
	}
	return reply("Relay is resumed. Mentions create jobs again.")
}

func (s *Side) status(ctx context.Context, reply func(string) error) error {
	st, err := s.d.Svc.JobStatus(ctx)
	if err != nil {
		_ = reply("Could not read status: " + core.PublicMessage(err))
		return err
	}
	paused := "running"
	if st.Paused {
		paused = "paused"
	}
	return reply(fmt.Sprintf("Relay is %s.\nAwaiting approval: %d\nNeeds decision: %d\nStalled: %d\nAwaiting project: %d",
		paused, st.AwaitingApproval, st.NeedsDecision, st.Stalled, st.AwaitingProject))
}

func (s *Side) sendToAgent(ctx context.Context, ev InteractionCreate, reply func(string) error) error {
	if ev.Target == nil {
		return reply("Use Send to Agent on a message.")
	}
	m := *ev.Target
	if seen, err := s.d.Svc.MessageSeen(ctx, m.ID); err != nil {
		_ = reply("Could not check the message: " + core.PublicMessage(err))
		return err
	} else if seen {
		return reply("That message was already sent to the agent.")
	}

	ch := ev.Channel
	channelID := m.ChannelID
	if channelID == "" {
		channelID = ch.ID
	}
	guildID := ch.GuildID
	if guildID == "" {
		guildID = m.GuildID
	}
	kind := ch.Kind
	if kind == "" {
		kind = domain.ChannelKindDM
		if guildID != "" {
			kind = domain.ChannelKindGuild
		}
	}

	repo := ""
	if kind == domain.ChannelKindGuild {
		mp, err := s.d.Svc.MappingForChannel(ctx, channelID)
		if err == nil && mp == nil && ch.ParentID != "" {
			mp, err = s.d.Svc.MappingForChannel(ctx, ch.ParentID)
		}
		if err != nil {
			_ = reply("Could not look up the project: " + core.PublicMessage(err))
			return err
		}
		if mp != nil {
			repo = mp.Repo
		}
	}

	name := "Direct message"
	if kind == domain.ChannelKindGuild {
		name = channelLabel(&ch, channelID)
	}
	one := []domain.DiscordMessage{m}
	job, err := s.d.Svc.CreateJob(ctx, core.Bundle{
		Source: domain.JobSource{
			Kind:        domain.SourceKindSendToAgent,
			GuildID:     guildIfGuild(kind, guildID),
			ChannelID:   channelID,
			ChannelName: name,
			ChannelKind: kind,
			MessageID:   m.ID,
			URL:         domain.MessageURL(guildIfGuild(kind, guildID), channelID, m.ID),
		},
		CanPost:          kind == domain.ChannelKindGuild && s.d.Discord.CanPostIn(ctx, channelID),
		Mentioner:        domain.User{ID: m.Author.ID, Name: m.Author.Name},
		ProjectRepo:      repo,
		TimelineMarkdown: renderTimeline(one, map[string]bool{m.ID: true}),
		Links:            extractLinks(one),
		Attachments:      s.downloadImages(ctx, one),
	})
	if err != nil {
		_ = reply("Could not create the job: " + core.PublicMessage(err))
		return err
	}
	text := fmt.Sprintf("Sent to the agent as job #%d: %s/jobs/%d", job.ID, s.d.Config.PublicURL, job.ID)
	if job.State == domain.JobStateAwaitingProject {
		text += "\nPick the project on the job page before the agent can start."
	}
	return reply(text)
}

func guildIfGuild(kind domain.ChannelKind, guildID string) string {
	if kind == domain.ChannelKindGuild {
		return guildID
	}
	return ""
}
