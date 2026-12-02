package discordside

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/clock"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

const (
	maxReplyChain     = 10
	maxJobAttachments = 20
)

// windowKey is the debounce key: one open window per (channel, mentioner).
type windowKey struct{ channelID, mentionerID string }

// window is an open debounce window. Fields are guarded by Side.mu.
type window struct {
	key        windowKey
	mention    domain.DiscordMessage
	deadline   time.Time
	hardCap    time.Time
	timer      clock.Timer
	ids        []string
	mentionIDs map[string]bool
	previous   *domain.JobID
	channel    *domain.DiscordChannel // known when it was fetched to find the parent
}

func (w *window) addMessage(id string, mention bool) {
	if !slices.Contains(w.ids, id) {
		w.ids = append(w.ids, id)
	}
	if mention {
		w.mentionIDs[id] = true
	}
}

func (s *Side) isOwner(id string) bool { return id != "" && id == s.ownerID }

func (s *Side) onMessage(ctx context.Context, m domain.DiscordMessage) error {
	if m.Author.Bot || s.isOwner(m.Author.ID) || m.GuildID == "" {
		return nil
	}
	settings, err := s.d.Svc.Settings(ctx)
	if err != nil {
		return err
	}
	key := windowKey{m.ChannelID, m.Author.ID}
	mention := s.isMention(ctx, m)

	// A message from someone with an open window resets it (mention or not).
	if s.extendWindow(key, m, mention, settings.Debounce()) {
		return nil
	}

	if !mention {
		return s.maybeFollowUp(ctx, m, false)
	}

	if seen, err := s.d.Svc.MessageSeen(ctx, m.ID); err != nil || seen {
		return err
	}
	route, err := s.route(ctx, m.ChannelID)
	if err != nil {
		return err
	}
	if route.mapping == nil {
		return nil
	}
	if settings.Paused {
		return s.d.Svc.Audit(ctx, domain.DiscordActor, domain.AuditActionPausedIgnore,
			"message:"+m.ID, fmt.Sprintf("mention by %s in %s ignored: Relay is paused", m.Author.Name, m.ChannelID))
	}

	target, err := s.d.Svc.FindFollowUpTarget(ctx, m.ChannelID, m.Author.ID)
	if err != nil {
		return err
	}
	if target.Open != nil {
		return s.appendFollowUp(ctx, target.Open.ID, m, true)
	}
	w := &window{key: key, mention: m, mentionIDs: map[string]bool{}, channel: route.channel}
	if target.Previous != nil {
		id := target.Previous.ID
		w.previous = &id
	}
	w.addMessage(m.ID, true)
	s.openWindow(w, settings)
	return nil
}

// maybeFollowUp appends a non-mention message from a mentioner whose recent job
// is still open. Anything else is ignored.
func (s *Side) maybeFollowUp(ctx context.Context, m domain.DiscordMessage, mention bool) error {
	target, err := s.d.Svc.FindFollowUpTarget(ctx, m.ChannelID, m.Author.ID)
	if err != nil || target.Open == nil {
		return err
	}
	settings, err := s.d.Svc.Settings(ctx)
	if err != nil || settings.Paused {
		return err
	}
	if seen, err := s.d.Svc.MessageSeen(ctx, m.ID); err != nil || seen {
		return err
	}
	return s.appendFollowUp(ctx, target.Open.ID, m, mention)
}

func (s *Side) appendFollowUp(ctx context.Context, jobID domain.JobID, m domain.DiscordMessage, mention bool) error {
	atts := s.downloadImages(ctx, []domain.DiscordMessage{m})
	return s.d.Svc.AppendUpdate(ctx, jobID, core.FollowUp{
		MessageID:   m.ID,
		Author:      domain.User{ID: m.Author.ID, Name: m.Author.Name},
		At:          m.Timestamp,
		Markdown:    renderMessage(m, mention),
		Attachments: atts,
	})
}

func (s *Side) onTyping(ctx context.Context, e TypingStart) {
	ext := 10 * time.Second
	if settings, err := s.d.Svc.Settings(ctx); err == nil {
		ext = settings.TypingExtension()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.windows[windowKey{e.ChannelID, e.UserID}]; w != nil {
		s.pushDeadlineLocked(w, s.d.Clock.Now().Add(ext))
	}
}

// extendWindow handles a message from the key's author when a window is open.
// It reports whether a window existed.
func (s *Side) extendWindow(key windowKey, m domain.DiscordMessage, mention bool, debounce time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.windows[key]
	if w == nil {
		return false
	}
	if slices.Contains(w.ids, m.ID) {
		return true // duplicate delivery
	}
	w.addMessage(m.ID, mention)
	s.pushDeadlineLocked(w, s.d.Clock.Now().Add(debounce))
	return true
}

// pushDeadlineLocked moves the window's deadline later, never beyond the hard cap.
func (s *Side) pushDeadlineLocked(w *window, to time.Time) {
	if to.After(w.hardCap) {
		to = w.hardCap
	}
	if !to.After(w.deadline) {
		return
	}
	w.deadline = to
	w.timer.Reset(to.Sub(s.d.Clock.Now()))
}

func (s *Side) openWindow(w *window, settings domain.Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing := s.windows[w.key]; existing != nil {
		// Lost a race with a concurrent delivery for the same key: just reset it.
		for _, id := range w.ids {
			existing.addMessage(id, w.mentionIDs[id])
		}
		s.pushDeadlineLocked(existing, s.d.Clock.Now().Add(settings.Debounce()))
		return
	}
	now := s.d.Clock.Now()
	w.deadline = now.Add(settings.Debounce())
	w.hardCap = now.Add(settings.DebounceHardCap())
	if w.deadline.After(w.hardCap) {
		w.deadline = w.hardCap
	}
	s.windows[w.key] = w
	w.timer = s.d.Clock.AfterFunc(w.deadline.Sub(now), func() { s.fire(w) })
}

func (s *Side) fire(w *window) {
	s.mu.Lock()
	if s.windows[w.key] != w {
		s.mu.Unlock()
		return
	}
	if now := s.d.Clock.Now(); now.Before(w.deadline) {
		w.timer.Reset(w.deadline.Sub(now))
		s.mu.Unlock()
		return
	}
	delete(s.windows, w.key)
	ctx := s.runCtx
	s.mu.Unlock()
	if err := s.finalize(ctx, w); err != nil {
		s.d.Log.Error("create job from mention failed", "message", w.mention.ID, "channel", w.key.channelID, "err", err)
	}
}

// route is where a channel's project comes from.
type route struct {
	mapping *domain.ChannelMapping
	channel *domain.DiscordChannel // set when it had to be fetched
}

// route finds the mapping for the channel, or for its parent when it is a
// thread or forum post.
func (s *Side) route(ctx context.Context, channelID string) (route, error) {
	mp, err := s.d.Svc.MappingForChannel(ctx, channelID)
	if err != nil || mp != nil {
		return route{mapping: mp}, err
	}
	ch, err := s.d.Discord.FetchChannel(ctx, channelID)
	if err != nil {
		return route{}, fmt.Errorf("fetch channel %s: %w", channelID, err)
	}
	if ch.ParentID == "" {
		return route{channel: &ch}, nil
	}
	mp, err = s.d.Svc.MappingForChannel(ctx, ch.ParentID)
	return route{mapping: mp, channel: &ch}, err
}

// isMention reports whether the message mentions the owner by user or by a
// role the owner holds. @everyone and @here never count by themselves.
func (s *Side) isMention(ctx context.Context, m domain.DiscordMessage) bool {
	if slices.Contains(m.MentionUserIDs, s.ownerID) {
		return true
	}
	if len(m.MentionRoleIDs) == 0 {
		return false
	}
	roles, err := s.ownerRoles(ctx, m.GuildID)
	if err != nil {
		s.d.Log.Warn("owner roles unavailable; role mention not counted", "guild", m.GuildID, "err", err)
		return false
	}
	for _, r := range m.MentionRoleIDs {
		if slices.Contains(roles, r) {
			return true
		}
	}
	return false
}

func (s *Side) ownerRoles(ctx context.Context, guildID string) ([]string, error) {
	now := s.d.Clock.Now()
	s.mu.Lock()
	c, ok := s.roles[guildID]
	s.mu.Unlock()
	if ok && now.Before(c.expires) {
		return c.ids, nil
	}
	ids, err := s.d.Discord.OwnerRoleIDs(ctx, guildID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.roles[guildID] = cachedRoles{ids: ids, expires: now.Add(ownerRolesTTL)}
	s.mu.Unlock()
	return ids, nil
}

// finalize runs when a window closes: it collects the conversation, renders the
// timeline, downloads attachments and creates the job.
func (s *Side) finalize(ctx context.Context, w *window) error {
	settings, err := s.d.Svc.Settings(ctx)
	if err != nil {
		return err
	}
	if settings.Paused {
		return s.d.Svc.Audit(ctx, domain.DiscordActor, domain.AuditActionPausedIgnore,
			"message:"+w.mention.ID, "mention dropped when its window closed: Relay is paused")
	}
	if seen, err := s.d.Svc.MessageSeen(ctx, w.mention.ID); err != nil || seen {
		return err
	}

	repo := ""
	if mp, err := s.projectFor(ctx, w); err != nil {
		return err
	} else if mp != nil {
		repo = mp.Repo
	}

	msgs := s.collectTimeline(ctx, w, settings.TimelineSize)
	ch := s.channelInfo(ctx, w)
	bundle := core.Bundle{
		Source: domain.JobSource{
			Kind:        domain.SourceKindMention,
			GuildID:     w.mention.GuildID,
			ChannelID:   w.key.channelID,
			ChannelName: channelLabel(ch, w.key.channelID),
			ChannelKind: domain.ChannelKindGuild,
			MessageID:   w.mention.ID,
			URL:         domain.MessageURL(w.mention.GuildID, w.key.channelID, w.mention.ID),
		},
		CanPost:          s.d.Discord.CanPostIn(ctx, w.key.channelID),
		Mentioner:        domain.User{ID: w.key.mentionerID, Name: w.mention.Author.Name},
		ProjectRepo:      repo,
		TimelineMarkdown: renderTimeline(msgs, w.mentionIDs),
		Links:            extractLinks(msgs),
		Attachments:      s.downloadImages(ctx, msgs),
		PreviousJobID:    w.previous,
		MessageIDs:       w.ids,
	}
	_, err = s.d.Svc.CreateJob(ctx, bundle)
	return err
}

func (s *Side) projectFor(ctx context.Context, w *window) (*domain.ChannelMapping, error) {
	r, err := s.route(ctx, w.key.channelID)
	return r.mapping, err
}

// channelInfo returns channel metadata when available; fetch failures only cost
// the channel name.
func (s *Side) channelInfo(ctx context.Context, w *window) *domain.DiscordChannel {
	if w.channel != nil {
		return w.channel
	}
	ch, err := s.d.Discord.FetchChannel(ctx, w.key.channelID)
	if err != nil {
		return nil
	}
	return &ch
}

func channelLabel(ch *domain.DiscordChannel, id string) string {
	if ch == nil || ch.Name == "" {
		return "#" + id
	}
	if ch.Name[0] == '#' {
		return ch.Name
	}
	return "#" + ch.Name
}

// collectTimeline fetches the latest messages of the channel (reflecting
// edits), makes sure the mention is in them and walks its reply chain. A
// fetch failure degrades to the mention message alone.
func (s *Side) collectTimeline(ctx context.Context, w *window, size int) []domain.DiscordMessage {
	channelID := w.key.channelID
	msgs, err := s.d.Discord.FetchChannelMessages(ctx, channelID, size, "")
	if err != nil {
		s.d.Log.Warn("timeline fetch failed; using the mention alone", "channel", channelID, "err", err)
		msgs = nil
	}
	byID := make(map[string]domain.DiscordMessage, len(msgs))
	for _, m := range msgs {
		byID[m.ID] = m
	}
	fetch := func(id string) (domain.DiscordMessage, bool) {
		if m, ok := byID[id]; ok {
			return m, true
		}
		m, err := s.d.Discord.FetchMessage(ctx, channelID, id)
		if err != nil {
			return domain.DiscordMessage{}, false
		}
		msgs = append(msgs, m)
		byID[id] = m
		return m, true
	}

	cur, ok := fetch(w.mention.ID)
	if !ok {
		cur = w.mention
		msgs = append(msgs, cur)
		byID[cur.ID] = cur
	}
	for hops := 0; hops < maxReplyChain && cur.ReferencedMessageID != ""; hops++ {
		next, ok := fetch(cur.ReferencedMessageID)
		if !ok {
			break
		}
		cur = next
	}
	sortChronological(msgs)
	return msgs
}

// downloadImages fetches the image attachments of msgs. A failed download is
// logged and skipped; the timeline still lists the attachment.
func (s *Side) downloadImages(ctx context.Context, msgs []domain.DiscordMessage) []core.NewAttachment {
	var out []core.NewAttachment
	for _, m := range msgs {
		for _, a := range m.Attachments {
			if len(out) >= maxJobAttachments {
				return out
			}
			if !isImage(a) {
				continue
			}
			dl, err := s.d.Discord.DownloadAttachment(ctx, a.URL)
			if err != nil {
				s.d.Log.Warn("attachment download failed", "attachment", a.ID, "err", err)
				continue
			}
			ct := dl.ContentType
			if ct == "" {
				ct = a.ContentType
			}
			out = append(out, core.NewAttachment{Filename: a.Filename, ContentType: ct, Data: dl.Data})
		}
	}
	return out
}
