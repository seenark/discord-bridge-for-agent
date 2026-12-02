package discordside

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// MaxAttachmentBytes caps one attachment download.
const MaxAttachmentBytes = 25 << 20

// Adapter implements core.Discord with discordgo.
type Adapter struct {
	session *discordgo.Session
	ownerID string
	appID   string
	http    *http.Client

	mu        sync.Mutex
	dmChannel string // cached DM channel with the owner

	// deferred holds interaction ids already acknowledged with a deferred
	// ephemeral response; RespondEphemeral then edits that response.
	deferred sync.Map
}

var _ core.Discord = (*Adapter)(nil)

// NewAdapter prepares a discordgo session; it does not connect.
func NewAdapter(cfg config.Config) (*Adapter, error) {
	s, err := discordgo.New("Bot " + cfg.DiscordBotToken)
	if err != nil {
		return nil, fmt.Errorf("discordgo: %w", err)
	}
	return &Adapter{
		session: s,
		ownerID: cfg.OwnerDiscordID,
		appID:   cfg.DiscordAppID,
		http:    &http.Client{Timeout: 60 * time.Second},
	}, nil
}

func (a *Adapter) applicationID() string {
	if a.appID != "" {
		return a.appID
	}
	if a.session.State != nil && a.session.State.User != nil {
		return a.session.State.User.ID // a bot's user id is its application id
	}
	return ""
}

func unavailable(op string, err error) error {
	return fmt.Errorf("%s: %w: %v", op, core.ErrDiscordUnavailable, err)
}

func (a *Adapter) FetchChannel(ctx context.Context, channelID string) (domain.DiscordChannel, error) {
	ch, err := a.session.Channel(channelID, discordgo.WithContext(ctx))
	if err != nil {
		return domain.DiscordChannel{}, unavailable("fetch channel", err)
	}
	return channelFromDiscordgo(ch), nil
}

func channelFromDiscordgo(ch *discordgo.Channel) domain.DiscordChannel {
	kind := domain.ChannelKindGuild
	if ch.GuildID == "" {
		kind = domain.ChannelKindDM
	}
	return domain.DiscordChannel{ID: ch.ID, GuildID: ch.GuildID, Name: ch.Name, Kind: kind, ParentID: ch.ParentID}
}

func (a *Adapter) FetchChannelMessages(ctx context.Context, channelID string, limit int, beforeID string) ([]domain.DiscordMessage, error) {
	if limit < 1 || limit > 100 {
		limit = 100
	}
	raw, err := a.session.ChannelMessages(channelID, limit, beforeID, "", "", discordgo.WithContext(ctx))
	if err != nil {
		return nil, unavailable("fetch messages", err)
	}
	out := make([]domain.DiscordMessage, 0, len(raw))
	for i := len(raw) - 1; i >= 0; i-- { // Discord returns newest first
		out = append(out, messageFromDiscordgo(raw[i]))
	}
	return out, nil
}

func (a *Adapter) FetchMessage(ctx context.Context, channelID, messageID string) (domain.DiscordMessage, error) {
	m, err := a.session.ChannelMessage(channelID, messageID, discordgo.WithContext(ctx))
	if err != nil {
		return domain.DiscordMessage{}, unavailable("fetch message", err)
	}
	return messageFromDiscordgo(m), nil
}

func (a *Adapter) OwnerRoleIDs(ctx context.Context, guildID string) ([]string, error) {
	m, err := a.session.GuildMember(guildID, a.ownerID, discordgo.WithContext(ctx))
	if err != nil {
		return nil, unavailable("fetch owner roles", err)
	}
	return slices.Clone(m.Roles), nil
}

// DownloadAttachment fetches a Discord CDN URL, refusing bodies over
// MaxAttachmentBytes.
func (a *Adapter) DownloadAttachment(ctx context.Context, url string) (core.Download, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return core.Download{}, unavailable("download attachment", err)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return core.Download{}, unavailable("download attachment", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return core.Download{}, unavailable("download attachment", fmt.Errorf("status %d", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxAttachmentBytes+1))
	if err != nil {
		return core.Download{}, unavailable("download attachment", err)
	}
	if len(data) > MaxAttachmentBytes {
		return core.Download{}, fmt.Errorf("download attachment: larger than %d bytes", MaxAttachmentBytes)
	}
	return core.Download{ContentType: resp.Header.Get("Content-Type"), Data: data}, nil
}

// CanPostIn is true for a guild channel the bot can see and send in.
func (a *Adapter) CanPostIn(ctx context.Context, channelID string) bool {
	ch, err := a.session.Channel(channelID, discordgo.WithContext(ctx))
	if err != nil || ch.GuildID == "" || a.session.State == nil || a.session.State.User == nil {
		return false
	}
	perms, err := a.session.UserChannelPermissions(a.session.State.User.ID, channelID)
	if err != nil {
		return false
	}
	send := int64(discordgo.PermissionSendMessages)
	if ch.IsThread() {
		send = discordgo.PermissionSendMessagesInThreads
	}
	return perms&discordgo.PermissionViewChannel != 0 && perms&send != 0
}

// PostReply replies to a message without pinging anyone except its author.
func (a *Adapter) PostReply(ctx context.Context, channelID, replyToMessageID, content string) (string, error) {
	noFail := false
	msg, err := a.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:         content,
		Reference:       &discordgo.MessageReference{MessageID: replyToMessageID, ChannelID: channelID, FailIfNotExists: &noFail},
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, RepliedUser: true},
	}, discordgo.WithContext(ctx))
	if err != nil {
		return "", unavailable("post reply", err)
	}
	return msg.ID, nil
}

func (a *Adapter) DMOwner(ctx context.Context, content string) error {
	channelID, err := a.ownerDM(ctx)
	if err != nil {
		return err
	}
	if _, err := a.session.ChannelMessageSend(channelID, content, discordgo.WithContext(ctx)); err != nil {
		return unavailable("dm owner", err)
	}
	return nil
}

func (a *Adapter) ownerDM(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dmChannel != "" {
		return a.dmChannel, nil
	}
	ch, err := a.session.UserChannelCreate(a.ownerID, discordgo.WithContext(ctx))
	if err != nil {
		return "", unavailable("open owner dm", err)
	}
	a.dmChannel = ch.ID
	return ch.ID, nil
}

// RespondEphemeral edits the deferred response when the interaction was
// acknowledged with one, otherwise answers it directly.
func (a *Adapter) RespondEphemeral(ctx context.Context, ref domain.InteractionRef, content string) error {
	i := &discordgo.Interaction{ID: ref.ID, Token: ref.Token, AppID: a.applicationID()}
	if _, ok := a.deferred.LoadAndDelete(ref.ID); ok {
		if _, err := a.session.InteractionResponseEdit(i, &discordgo.WebhookEdit{Content: &content}, discordgo.WithContext(ctx)); err != nil {
			return unavailable("respond to interaction", err)
		}
		return nil
	}
	err := a.session.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: content, Flags: discordgo.MessageFlagsEphemeral},
	}, discordgo.WithContext(ctx))
	if err != nil {
		return unavailable("respond to interaction", err)
	}
	return nil
}

// messageFromDiscordgo converts a gateway or REST message. The display name is
// nick (gateway events carry the member) > global name > username.
func messageFromDiscordgo(m *discordgo.Message) domain.DiscordMessage {
	out := domain.DiscordMessage{
		ID:                  m.ID,
		ChannelID:           m.ChannelID,
		GuildID:             m.GuildID,
		Content:             m.Content,
		Timestamp:           m.Timestamp,
		EditedAt:            m.EditedTimestamp,
		MentionRoleIDs:      slices.Clone(m.MentionRoles),
		MentionEveryone:     m.MentionEveryone,
		ReferencedMessageID: "",
	}
	if m.Author != nil {
		name := m.Author.GlobalName
		if name == "" {
			name = m.Author.Username
		}
		if m.Member != nil && m.Member.Nick != "" {
			name = m.Member.Nick
		}
		out.Author = domain.DiscordAuthor{ID: m.Author.ID, Name: name, Bot: m.Author.Bot}
	}
	if m.MessageReference != nil && m.MessageReference.Type == discordgo.MessageReferenceTypeDefault {
		out.ReferencedMessageID = m.MessageReference.MessageID
	}
	for _, u := range m.Mentions {
		out.MentionUserIDs = append(out.MentionUserIDs, u.ID)
	}
	for _, at := range m.Attachments {
		out.Attachments = append(out.Attachments, domain.DiscordAttachment{
			ID: at.ID, Filename: at.Filename, ContentType: at.ContentType, Size: int64(at.Size), URL: at.URL,
		})
	}
	for _, e := range m.Embeds {
		out.Embeds = append(out.Embeds, domain.DiscordEmbed{URL: e.URL, Title: e.Title, Description: e.Description})
	}
	return out
}
