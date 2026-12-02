package discordside

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// MentionMarker is the literal the web app highlights in timeline lines.
const MentionMarker = "[mention]"

var urlPattern = regexp.MustCompile(`https?://[^\s<>"'()\[\]]+`)

// renderMessage renders one message as a Markdown block: a header line with
// author, time and the mention marker, then content, then placeholders for
// attachments and embeds.
func renderMessage(m domain.DiscordMessage, marked bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**%s** (%s)", m.Author.Name, m.Timestamp.UTC().Format("2006-01-02 15:04:05 UTC"))
	if m.EditedAt != nil {
		b.WriteString(" (edited)")
	}
	if marked {
		b.WriteString(" " + MentionMarker)
	}
	b.WriteString(":\n")
	if strings.TrimSpace(m.Content) != "" {
		b.WriteString(m.Content)
		b.WriteString("\n")
	}
	for _, a := range m.Attachments {
		fmt.Fprintf(&b, "[attachment: %s (%s, %d bytes)]\n", a.Filename, orUnknown(a.ContentType), a.Size)
	}
	for _, e := range m.Embeds {
		parts := []string{}
		if e.Title != "" {
			parts = append(parts, e.Title)
		}
		if e.URL != "" {
			parts = append(parts, e.URL)
		}
		if e.Description != "" {
			parts = append(parts, e.Description)
		}
		fmt.Fprintf(&b, "[embed: %s]\n", strings.Join(parts, " — "))
	}
	return strings.TrimRight(b.String(), "\n")
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown type"
	}
	return s
}

// renderTimeline renders messages in order, blank-line separated. Messages whose
// id is in marked carry the mention marker.
func renderTimeline(msgs []domain.DiscordMessage, marked map[string]bool) string {
	blocks := make([]string, 0, len(msgs))
	for _, m := range msgs {
		blocks = append(blocks, renderMessage(m, marked[m.ID]))
	}
	return strings.Join(blocks, "\n\n")
}

// extractLinks returns the distinct URLs in message content and embeds, in
// order of appearance.
func extractLinks(msgs []domain.DiscordMessage) []string {
	seen := map[string]bool{}
	links := []string{}
	add := func(u string) {
		u = strings.TrimRight(u, ".,;:!?")
		if u != "" && !seen[u] {
			seen[u] = true
			links = append(links, u)
		}
	}
	for _, m := range msgs {
		for _, u := range urlPattern.FindAllString(m.Content, -1) {
			add(u)
		}
		for _, e := range m.Embeds {
			add(e.URL)
		}
	}
	return links
}

// sortChronological orders by timestamp, then by snowflake id.
func sortChronological(msgs []domain.DiscordMessage) {
	sort.SliceStable(msgs, func(i, j int) bool {
		a, b := msgs[i], msgs[j]
		if !a.Timestamp.Equal(b.Timestamp) {
			return a.Timestamp.Before(b.Timestamp)
		}
		if len(a.ID) != len(b.ID) {
			return len(a.ID) < len(b.ID)
		}
		return a.ID < b.ID
	})
}

func isImage(a domain.DiscordAttachment) bool {
	if a.ContentType != "" {
		return strings.HasPrefix(a.ContentType, "image/")
	}
	name := strings.ToLower(a.Filename)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}
