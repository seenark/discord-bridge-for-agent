package testkit

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// JobSeed describes a job row to insert. Zero fields get defaults: state
// pending, channel "chan-1" in "guild-1", mentioner "user-1"/"Somchai".
type JobSeed struct {
	State            domain.JobState
	Kind             domain.SourceKind
	GuildID          string
	ChannelID        string
	ChannelName      string
	ChannelKind      domain.ChannelKind
	MessageID        string
	MentionerID      string
	MentionerName    string
	Repo             string
	TimelineMarkdown string
	Links            []string
	PreviousJobID    *domain.JobID
	CreatedAt        time.Time // default: the fake clock's now
	// Lease fields apply to claimed jobs.
	LeaseID          domain.LeaseID
	LeaseExpiresAt   time.Time
	LeaseExpiryCount int
}

var seedSeq int

// SeedJob inserts a job row directly and returns its id.
func (a *App) SeedJob(s JobSeed) domain.JobID {
	a.T.Helper()
	seedSeq++
	def := func(v *string, d string) {
		if *v == "" {
			*v = d
		}
	}
	if s.State == "" {
		s.State = domain.JobStatePending
	}
	if s.Kind == "" {
		s.Kind = domain.SourceKindMention
	}
	if s.ChannelKind == "" {
		s.ChannelKind = domain.ChannelKindGuild
	}
	def(&s.GuildID, "guild-1")
	def(&s.ChannelID, "chan-1")
	def(&s.ChannelName, "#backend")
	def(&s.MessageID, "msg-"+strconv.Itoa(seedSeq))
	def(&s.MentionerID, "user-1")
	def(&s.MentionerName, "Somchai")
	def(&s.TimelineMarkdown, "**Somchai**: @owner the login page is broken")
	if s.CreatedAt.IsZero() {
		s.CreatedAt = a.Clock.Now()
	}
	links, _ := json.Marshal(append([]string{}, s.Links...))
	guild := s.GuildID
	if s.ChannelKind == domain.ChannelKindDM {
		guild = ""
	}
	var leaseID, leaseExp any
	if s.LeaseID != "" {
		leaseID = string(s.LeaseID)
		leaseExp = store.Ms(s.LeaseExpiresAt)
	}
	var prev any
	if s.PreviousJobID != nil {
		prev = int64(*s.PreviousJobID)
	}
	res, err := a.Store.DB.Exec(`INSERT INTO jobs (state, source_kind, guild_id, channel_id, channel_name,
		channel_kind, message_id, source_url, can_post, mentioner_id, mentioner_name, project_repo,
		previous_job_id, timeline_markdown, links_json, lease_id, lease_expires_at, lease_expiry_count,
		created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,1,?,?,?,?,?,?,?,?,?,?,?)`,
		string(s.State), string(s.Kind), guild, s.ChannelID, s.ChannelName, string(s.ChannelKind),
		s.MessageID, domain.MessageURL(guild, s.ChannelID, s.MessageID), s.MentionerID, s.MentionerName,
		s.Repo, prev, s.TimelineMarkdown, string(links), leaseID, leaseExp, s.LeaseExpiryCount,
		store.Ms(s.CreatedAt), store.Ms(s.CreatedAt))
	if err != nil {
		a.T.Fatalf("testkit: seed job: %v", err)
	}
	id, _ := res.LastInsertId()
	return domain.JobID(id)
}

// SeedAttachment stores bytes under DATA_DIR and inserts the attachment row.
func (a *App) SeedAttachment(jobID domain.JobID, filename, contentType string, data []byte) domain.AttachmentID {
	a.T.Helper()
	rel := filepath.Join("attachments", jobID.String(), strconv.FormatInt(time.Now().UnixNano(), 36)+"-"+filename)
	abs := filepath.Join(a.Config.DataDir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		a.T.Fatalf("testkit: %v", err)
	}
	if err := os.WriteFile(abs, data, 0o640); err != nil {
		a.T.Fatalf("testkit: %v", err)
	}
	res, err := a.Store.DB.Exec(`INSERT INTO attachments (job_id, filename, content_type, size, path, created_at)
		VALUES (?,?,?,?,?,?)`, int64(jobID), filename, contentType, len(data), rel, store.Ms(a.Clock.Now()))
	if err != nil {
		a.T.Fatalf("testkit: seed attachment: %v", err)
	}
	id, _ := res.LastInsertId()
	return domain.AttachmentID(id)
}

// MapChannel inserts a project mapping.
func (a *App) MapChannel(channelID, repo string) {
	a.T.Helper()
	_, err := a.Store.DB.Exec(`INSERT INTO channel_mappings (guild_id, channel_id, channel_name, repo, created_at)
		VALUES ('guild-1', ?, ?, ?, ?)`, channelID, "#"+channelID, repo, store.Ms(a.Clock.Now()))
	if err != nil {
		a.T.Fatalf("testkit: map channel: %v", err)
	}
}

// CreateKey inserts an API key valid for 90 days and returns its plaintext.
func (a *App) CreateKey(name string, scopes ...domain.Scope) string {
	a.T.Helper()
	return a.CreateKeyExpiring(name, a.Clock.Now().AddDate(0, 0, 90), scopes...)
}

// CreateKeyExpiring is CreateKey with an explicit expiry.
func (a *App) CreateKeyExpiring(name string, expires time.Time, scopes ...domain.Scope) string {
	a.T.Helper()
	if len(scopes) == 0 {
		scopes = []domain.Scope{domain.ScopeJobsRead, domain.ScopeJobsWork}
	}
	plain, err := domain.NewAPIKeyPlaintext()
	if err != nil {
		a.T.Fatal(err)
	}
	csv := ""
	for i, s := range scopes {
		if i > 0 {
			csv += ","
		}
		csv += string(s)
	}
	_, err = a.Store.DB.Exec(`INSERT INTO api_keys (name, key_hash, prefix, scopes, expires_at, created_at)
		VALUES (?,?,?,?,?,?)`, name, domain.HashAPIKey(plain), domain.DisplayPrefix(plain), csv,
		store.Ms(expires), store.Ms(a.Clock.Now()))
	if err != nil {
		a.T.Fatalf("testkit: create key: %v", err)
	}
	return plain
}

func randomToken() string {
	var b [24]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
