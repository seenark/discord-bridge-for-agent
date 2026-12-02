package testkit

import (
	"fmt"
	"slices"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/discordside"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// Helpers for seam 2 (Discord events). Messages are built and recorded in the
// FakeDiscord history; tests feed them to the Discord side with Emit.

// DefaultGuildID is the guild of messages built by Say.
const DefaultGuildID = "guild-1"

// Author builds a human message author.
func Author(id, name string) domain.DiscordAuthor { return domain.DiscordAuthor{ID: id, Name: name} }

// Channel registers a guild channel (or thread when parentID is set) with the
// fake Discord so FetchChannel works.
func (a *App) Channel(id, name, parentID string) {
	a.Discord.SetChannel(domain.DiscordChannel{
		ID: id, GuildID: DefaultGuildID, Name: name, Kind: domain.ChannelKindGuild, ParentID: parentID,
	})
}

// Say builds a message at the fake clock's current time, appends it to the
// channel history and returns it. It does not deliver it; call Emit.
func (a *App) Say(channelID string, author domain.DiscordAuthor, content string, mods ...func(*domain.DiscordMessage)) domain.DiscordMessage {
	m := domain.DiscordMessage{
		ID:        a.Discord.NewID(),
		ChannelID: channelID,
		GuildID:   DefaultGuildID,
		Author:    author,
		Content:   content,
		Timestamp: a.Clock.Now(),
	}
	for _, f := range mods {
		f(&m)
	}
	a.Discord.AddMessage(m)
	return m
}

// MentionsOwner marks a message as a user mention of the owner.
func MentionsOwner(m *domain.DiscordMessage) {
	m.MentionUserIDs = append(m.MentionUserIDs, DefaultOwnerID)
}

// MentionsRole marks a message as mentioning a role.
func MentionsRole(roleID string) func(*domain.DiscordMessage) {
	return func(m *domain.DiscordMessage) { m.MentionRoleIDs = append(m.MentionRoleIDs, roleID) }
}

// WithAttachment adds an attachment and scripts its download.
func (a *App) WithAttachment(filename, contentType string, data []byte) func(*domain.DiscordMessage) {
	return func(m *domain.DiscordMessage) {
		id := a.Discord.NewID()
		url := "https://cdn.example/" + id + "/" + filename
		a.Discord.SetDownload(url, contentType, data)
		m.Attachments = append(m.Attachments, domain.DiscordAttachment{
			ID: id, Filename: filename, ContentType: contentType, Size: int64(len(data)), URL: url,
		})
	}
}

// Deliver is Say followed by Emit(MessageCreate).
func (a *App) Deliver(channelID string, author domain.DiscordAuthor, content string, mods ...func(*domain.DiscordMessage)) domain.DiscordMessage {
	a.T.Helper()
	m := a.Say(channelID, author, content, mods...)
	a.Emit(discordside.MessageCreate{Message: m})
	return m
}

// Interaction builds an owner-or-not command invocation with unique ids.
func (a *App) Interaction(kind discordside.InteractionKind, userID string) discordside.InteractionCreate {
	n := a.Discord.NewID()
	return discordside.InteractionCreate{
		Ref:    domain.InteractionRef{ID: "i-" + n, Token: "tok-" + n},
		Kind:   kind,
		UserID: userID,
	}
}

// Jobs lists every job as the owner sees it, oldest first.
func (a *App) Jobs() []api.JobSummary {
	a.T.Helper()
	var resp api.JobListResponse
	r := a.LoginOwner().Get("/api/jobs?limit=200")
	if r.Status != 200 {
		a.T.Fatalf("testkit: list jobs: %d %s", r.Status, r.Body)
	}
	r.JSON(&resp)
	slices.Reverse(resp.Jobs)
	return resp.Jobs
}

// JobDetail fetches one job as the owner sees it.
func (a *App) JobDetail(id domain.JobID) api.JobDetail {
	a.T.Helper()
	var d api.JobDetail
	r := a.LoginOwner().Get(fmt.Sprintf("/api/jobs/%d", id))
	if r.Status != 200 {
		a.T.Fatalf("testkit: job detail %d: %d %s", id, r.Status, r.Body)
	}
	r.JSON(&d)
	return d
}

// AuditActions lists audit entries (newest first) as the owner sees them.
func (a *App) AuditActions() []domain.AuditEntry {
	a.T.Helper()
	var resp api.AuditListResponse
	r := a.LoginOwner().Get("/api/audit?limit=200")
	if r.Status != 200 {
		a.T.Fatalf("testkit: audit: %d %s", r.Status, r.Body)
	}
	r.JSON(&resp)
	return resp.Entries
}
