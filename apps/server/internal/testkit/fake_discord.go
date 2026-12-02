package testkit

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// PostCall is one PostReply call.
type PostCall struct {
	ChannelID        string
	ReplyToMessageID string
	Content          string
	MessageID        string // assigned id when the post succeeded
	Err              error
}

// EphemeralCall is one RespondEphemeral call.
type EphemeralCall struct {
	Ref     domain.InteractionRef
	Content string
}

// FakeDiscord is a scriptable core.Discord that records what Core sends.
type FakeDiscord struct {
	mu         sync.Mutex
	channels   map[string]domain.DiscordChannel
	messages   map[string][]domain.DiscordMessage
	ownerRoles map[string][]string
	downloads  map[string]core.Download
	cannotPost map[string]bool
	fetchErr   error
	postErr    error
	dmErr      error
	nextID     int64
	posts      []PostCall
	dms        []string
	ephemerals []EphemeralCall
}

var _ core.Discord = (*FakeDiscord)(nil)

func newFakeDiscord() *FakeDiscord {
	return &FakeDiscord{
		channels:   map[string]domain.DiscordChannel{},
		messages:   map[string][]domain.DiscordMessage{},
		ownerRoles: map[string][]string{},
		downloads:  map[string]core.Download{},
		cannotPost: map[string]bool{},
		nextID:     1_000_000,
	}
}

// ---- Scripting ----------------------------------------------------------

// NewID returns a fresh, increasing Discord-style id.
func (f *FakeDiscord) NewID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	return strconv.FormatInt(f.nextID, 10)
}

// SetChannel registers channel metadata for FetchChannel.
func (f *FakeDiscord) SetChannel(ch domain.DiscordChannel) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[ch.ID] = ch
}

// AddMessage appends a message to its channel's history (chronological order).
func (f *FakeDiscord) AddMessage(m domain.DiscordMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages[m.ChannelID] = append(f.messages[m.ChannelID], m)
}

// EditMessage changes a stored message's content, as a Discord edit would.
func (f *FakeDiscord) EditMessage(channelID, messageID, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, m := range f.messages[channelID] {
		if m.ID == messageID {
			f.messages[channelID][i].Content = content
		}
	}
}

// SetOwnerRoles scripts OwnerRoleIDs for a guild.
func (f *FakeDiscord) SetOwnerRoles(guildID string, roleIDs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ownerRoles[guildID] = roleIDs
}

// SetDownload scripts the bytes behind an attachment URL.
func (f *FakeDiscord) SetDownload(url, contentType string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downloads[url] = core.Download{ContentType: contentType, Data: data}
}

// SetCannotPost marks a channel where the bot cannot post (DMs, foreign servers).
func (f *FakeDiscord) SetCannotPost(channelID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cannotPost[channelID] = true
}

// FailFetches makes every fetch method return err (nil clears it).
func (f *FakeDiscord) FailFetches(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetchErr = err
}

// FailPosts makes PostReply return err (nil clears it).
func (f *FakeDiscord) FailPosts(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.postErr = err
}

// FailDMs makes DMOwner return err (nil clears it).
func (f *FakeDiscord) FailDMs(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dmErr = err
}

// ---- Recorded calls -------------------------------------------------------

func (f *FakeDiscord) Posts() []PostCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]PostCall(nil), f.posts...)
}

func (f *FakeDiscord) DMs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dms...)
}

func (f *FakeDiscord) Ephemerals() []EphemeralCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]EphemeralCall(nil), f.ephemerals...)
}

// ---- core.Discord ---------------------------------------------------------

func (f *FakeDiscord) FetchChannel(_ context.Context, channelID string) (domain.DiscordChannel, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetchErr != nil {
		return domain.DiscordChannel{}, f.fetchErr
	}
	ch, ok := f.channels[channelID]
	if !ok {
		return domain.DiscordChannel{}, fmt.Errorf("fake discord: unknown channel %q (call SetChannel)", channelID)
	}
	return ch, nil
}

func (f *FakeDiscord) FetchChannelMessages(_ context.Context, channelID string, limit int, beforeID string) ([]domain.DiscordMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	msgs := f.messages[channelID]
	if beforeID != "" {
		for i, m := range msgs {
			if m.ID == beforeID {
				msgs = msgs[:i]
				break
			}
		}
	}
	if limit > 0 && len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return append([]domain.DiscordMessage(nil), msgs...), nil
}

func (f *FakeDiscord) FetchMessage(_ context.Context, channelID, messageID string) (domain.DiscordMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetchErr != nil {
		return domain.DiscordMessage{}, f.fetchErr
	}
	for _, m := range f.messages[channelID] {
		if m.ID == messageID {
			return m, nil
		}
	}
	return domain.DiscordMessage{}, fmt.Errorf("fake discord: unknown message %s/%s", channelID, messageID)
}

func (f *FakeDiscord) OwnerRoleIDs(_ context.Context, guildID string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return append([]string(nil), f.ownerRoles[guildID]...), nil
}

func (f *FakeDiscord) DownloadAttachment(_ context.Context, url string) (core.Download, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetchErr != nil {
		return core.Download{}, f.fetchErr
	}
	d, ok := f.downloads[url]
	if !ok {
		return core.Download{}, fmt.Errorf("fake discord: no download scripted for %q (call SetDownload)", url)
	}
	return d, nil
}

func (f *FakeDiscord) CanPostIn(_ context.Context, channelID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.cannotPost[channelID]
}

func (f *FakeDiscord) PostReply(_ context.Context, channelID, replyTo, content string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := PostCall{ChannelID: channelID, ReplyToMessageID: replyTo, Content: content}
	if f.postErr != nil {
		call.Err = f.postErr
		f.posts = append(f.posts, call)
		return "", f.postErr
	}
	f.nextID++
	call.MessageID = strconv.FormatInt(f.nextID, 10)
	f.posts = append(f.posts, call)
	return call.MessageID, nil
}

func (f *FakeDiscord) DMOwner(_ context.Context, content string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dms = append(f.dms, content)
	return f.dmErr
}

func (f *FakeDiscord) RespondEphemeral(_ context.Context, ref domain.InteractionRef, content string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ephemerals = append(f.ephemerals, EphemeralCall{Ref: ref, Content: content})
	return nil
}
