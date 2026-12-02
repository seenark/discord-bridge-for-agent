package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// Demo data lives in channels and messages whose ids start with demoPrefix; a
// job with such a message id is the marker that the demo was already seeded.
const demoPrefix = "demo-"

const (
	demoGuild    = "1100000000000000001"
	demoBackend  = "1100000000000000101"
	demoFrontend = "1100000000000000102"
	demoDM       = "1100000000000000901"
)

// demoMsg is one line of a demo timeline.
type demoMsg struct {
	author string
	ago    time.Duration // before the job was created
	text   string
	mark   bool
}

type demoAttachment struct {
	filename string
	width    int
	height   int
	accent   color.RGBA
}

type demoJob struct {
	state       domain.JobState
	age         time.Duration // how long ago the job was created
	kind        domain.SourceKind
	channelID   string
	channelName string
	dm          bool
	mentioner   domain.User
	repo        string
	messages    []demoMsg
	links       []string
	attachments []demoAttachment
	updates     []demoMsg // follow-ups appended after creation

	result   *domain.Result
	decision *domain.DecisionRequest
	// claimed jobs
	leaseExpiresIn time.Duration
	expiryCount    int
	skipReason     string
	category       string
	postedReply    string
	postError      string
}

// SeedDemo inserts a few demo jobs (one per interesting state) so the owner
// can click through the web app in dev mode. It does nothing when the demo is
// already there, so `relay seed` can be run repeatedly.
func (s *Service) SeedDemo(ctx context.Context) error {
	var existing int
	if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE message_id LIKE ?`, demoPrefix+"%").Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		s.log.Info("demo data already present, nothing to do", "jobs", existing)
		return nil
	}
	now := s.clock.Now()
	var files []string
	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		for _, m := range []domain.ChannelMapping{
			{GuildID: demoGuild, ChannelID: demoBackend, ChannelName: "#backend", Repo: "acme/api"},
			{GuildID: demoGuild, ChannelID: demoFrontend, ChannelName: "#frontend", Repo: "acme/web"},
		} {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO channel_mappings (guild_id, channel_id, channel_name, repo, created_at)
				VALUES (?, ?, ?, ?, ?)`, m.GuildID, m.ChannelID, m.ChannelName, m.Repo, store.Ms(now)); err != nil {
				return err
			}
		}
		for i, d := range demoJobs() {
			paths, err := s.insertDemoJob(ctx, tx, i+1, d, now)
			if err != nil {
				return fmt.Errorf("demo job %d: %w", i+1, err)
			}
			files = append(files, paths...)
		}
		return store.AppendAudit(ctx, tx, now, domain.SystemActor, domain.AuditActionJobCreated, "", "seeded demo data")
	})
	if err != nil {
		for _, rel := range files {
			_ = os.Remove(filepath.Join(s.store.DataDir, rel))
		}
		return err
	}
	s.log.Info("seeded demo data", "jobs", len(demoJobs()))
	return nil
}

func renderDemo(msgs []demoMsg, created time.Time) string {
	blocks := make([]string, 0, len(msgs))
	for _, m := range msgs {
		at := created.Add(-m.ago).UTC().Format("2006-01-02 15:04:05 UTC")
		head := fmt.Sprintf("**%s** (%s)", m.author, at)
		if m.mark {
			head += " [mention]"
		}
		blocks = append(blocks, head+":\n"+m.text)
	}
	return strings.Join(blocks, "\n\n")
}

func (s *Service) insertDemoJob(ctx context.Context, tx *sql.Tx, n int, d demoJob, now time.Time) ([]string, error) {
	created := now.Add(-d.age)
	msgID := fmt.Sprintf("%sm%d", demoPrefix, n)
	guild := demoGuild
	chKind := domain.ChannelKindGuild
	if d.dm {
		guild, chKind = "", domain.ChannelKindDM
	}
	links, _ := json.Marshal(append([]string{}, d.links...))
	var leaseID, leaseExp any
	if d.state == domain.JobStateClaimed {
		leaseID = fmt.Sprintf("demo-lease-%d", n)
		leaseExp = store.Ms(now.Add(d.leaseExpiresIn))
	}
	var finished, postedAt any
	updated := created
	if d.state.Terminal() {
		fin := created.Add(40 * time.Minute)
		finished, updated = store.Ms(fin), fin
		if d.postedReply != "" {
			postedAt = store.Ms(fin)
		}
	}
	postedMsg := ""
	if d.postedReply != "" && !d.dm {
		postedMsg = fmt.Sprintf("%s-reply-%d", demoPrefix, n)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO jobs (state, source_kind, guild_id, channel_id, channel_name, channel_kind,
		message_id, source_url, can_post, mentioner_id, mentioner_name, project_repo, timeline_markdown, links_json,
		category, skip_reason, post_error, posted_reply, posted_message_id, posted_at, lease_id, lease_expires_at,
		lease_expiry_count, created_at, updated_at, finished_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		string(d.state), string(d.kind), guild, d.channelID, d.channelName, string(chKind), msgID,
		domain.MessageURL(guild, d.channelID, msgID), boolInt(!d.dm), d.mentioner.ID, d.mentioner.Name, d.repo,
		renderDemo(d.messages, created), string(links), d.category, d.skipReason, d.postError, d.postedReply,
		postedMsg, postedAt, leaseID, leaseExp, d.expiryCount, store.Ms(created), store.Ms(updated), finished)
	if err != nil {
		return nil, err
	}
	jobID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	var files []string
	for i, a := range d.attachments {
		data, err := demoPNG(a)
		if err != nil {
			return files, err
		}
		rel := filepath.Join("attachments", fmt.Sprint(jobID), fmt.Sprintf("demo-%d-%s", i+1, a.filename))
		abs := filepath.Join(s.store.DataDir, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			return files, err
		}
		if err := os.WriteFile(abs, data, 0o640); err != nil {
			return files, err
		}
		files = append(files, rel)
		if _, err := tx.ExecContext(ctx, `INSERT INTO attachments (job_id, filename, content_type, size, path, created_at)
			VALUES (?,?,?,?,?,?)`, jobID, a.filename, "image/png", len(data), rel, store.Ms(created)); err != nil {
			return files, err
		}
	}
	for i, u := range d.updates {
		at := created.Add(u.ago)
		if _, err := tx.ExecContext(ctx, `INSERT INTO job_updates (job_id, message_id, author_id, author_name, at, markdown)
			VALUES (?,?,?,?,?,?)`, jobID, fmt.Sprintf("%su%d-%d", demoPrefix, n, i+1), d.mentioner.ID, u.author,
			store.Ms(at), fmt.Sprintf("**%s** (%s):\n%s", u.author, at.UTC().Format("2006-01-02 15:04:05 UTC"), u.text)); err != nil {
			return files, err
		}
	}
	if r := d.result; r != nil {
		arts, _ := json.Marshal(r.Artifacts)
		if _, err := tx.ExecContext(ctx, `INSERT INTO results (job_id, category, confidence, summary, artifacts_json,
			draft_reply, approved_reply, created_at) VALUES (?,?,?,?,?,?,?,?)`, jobID, r.Category, r.Confidence, r.Summary,
			string(arts), r.DraftReply, r.ApprovedReply, store.Ms(created.Add(30*time.Minute))); err != nil {
			return files, err
		}
	}
	if dr := d.decision; dr != nil {
		opts, _ := json.Marshal(dr.Options)
		if _, err := tx.ExecContext(ctx, `INSERT INTO decision_requests (job_id, question, options_json, created_at)
			VALUES (?,?,?,?)`, jobID, dr.Question, string(opts), store.Ms(created.Add(20*time.Minute))); err != nil {
			return files, err
		}
	}
	return files, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// demoPNG draws a small screenshot-like image: a window frame, a title bar in
// the accent colour and a few text-like bars.
func demoPNG(a demoAttachment) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, a.width, a.height))
	paint := func(r image.Rectangle, c color.RGBA) {
		for y := r.Min.Y; y < r.Max.Y && y < a.height; y++ {
			for x := r.Min.X; x < r.Max.X && x < a.width; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	paint(img.Bounds(), color.RGBA{R: 245, G: 246, B: 248, A: 255})
	paint(image.Rect(0, 0, a.width, 18), a.accent)
	paint(image.Rect(10, 6, 26, 12), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	for i, w := range []int{a.width - 40, a.width - 80, a.width - 60, a.width - 110} {
		paint(image.Rect(16, 34+i*16, 16+max(w, 20), 42+i*16), color.RGBA{R: 205, G: 209, B: 216, A: 255})
	}
	paint(image.Rect(16, a.height-34, 16+a.width/3, a.height-14), a.accent)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func demoJobs() []demoJob {
	red := color.RGBA{R: 214, G: 64, B: 69, A: 255}
	blue := color.RGBA{R: 59, G: 111, B: 224, A: 255}
	return []demoJob{
		{
			state: domain.JobStateAwaitingApproval, age: 95 * time.Minute, kind: domain.SourceKindMention,
			channelID: demoBackend, channelName: "#backend", mentioner: domain.User{ID: "1200000000000000001", Name: "Somchai"},
			repo: "acme/api", category: "bug_fix",
			messages: []demoMsg{
				{"Mia", 9 * time.Minute, "anyone seen the login page acting up since the deploy?", false},
				{"Somchai", 3 * time.Minute, "@owner users get a 500 right after entering the OTP, screenshot attached. It started after the 14:00 release.", true},
				{"Somchai", 2 * time.Minute, "[attachment: login-500.png (image/png)]\n[attachment: network-tab.png (image/png)]", false},
			},
			links:       []string{"https://status.acme.example/incidents/412"},
			attachments: []demoAttachment{{"login-500.png", 240, 150, red}, {"network-tab.png", 240, 150, blue}},
			updates:     []demoMsg{{"Somchai", 6 * time.Minute, "also only happens on Safari, Chrome is fine", false}},
			result: &domain.Result{
				Category: "bug_fix", Confidence: 0.82,
				Summary: "The OTP verify handler dereferenced a nil session when the cookie was set with SameSite=None on Safari. Added a nil check and a regression test; checks pass locally.",
				Artifacts: []domain.Artifact{
					{Kind: domain.ArtifactKindBranch, Label: "fix/otp-nil-session", URL: "https://github.com/acme/api/tree/fix/otp-nil-session"},
					{Kind: domain.ArtifactKindLink, Label: "Worktree path: ~/orca/workspaces/acme-api/fix-otp-nil-session"},
					{Kind: domain.ArtifactKindCommit, Label: "Guard nil session in VerifyOTP", URL: "https://github.com/acme/api/commit/9f3c2ab"},
				},
				DraftReply: "Thanks for the report, Somchai. The 500 after the OTP step was a missing nil check on the session when Safari sends the cookie differently. A fix is ready for review and should ship with the next release.",
			},
		},
		{
			state: domain.JobStateNeedsDecision, age: 3 * time.Hour, kind: domain.SourceKindMention,
			channelID: demoFrontend, channelName: "#frontend", mentioner: domain.User{ID: "1200000000000000002", Name: "Narin"},
			repo: "acme/web",
			messages: []demoMsg{
				{"Narin", 4 * time.Minute, "@owner can the CSV export include archived projects too? Finance keeps asking.", true},
			},
			decision: &domain.DecisionRequest{
				Question: "Should the CSV export include archived projects? It changes the file size and the column set.",
				Options:  []string{"Include archived, add an 'archived' column", "Only active projects", "Add a checkbox in the export dialog"},
			},
		},
		{
			state: domain.JobStateAwaitingProject, age: 25 * time.Minute, kind: domain.SourceKindSendToAgent,
			channelID: demoDM, channelName: "DM with Pim", dm: true, mentioner: domain.User{ID: "1200000000000000003", Name: "Pim"},
			messages: []demoMsg{
				{"Pim", 0, "hey, the invoices PDF has the wrong VAT line for Thai customers. Can you look at it when you have a minute?", true},
			},
		},
		{
			state: domain.JobStatePending, age: 12 * time.Minute, kind: domain.SourceKindMention,
			channelID: demoBackend, channelName: "#backend", mentioner: domain.User{ID: "1200000000000000004", Name: "Arthit"},
			repo: "acme/api",
			messages: []demoMsg{
				{"Arthit", 70 * time.Second, "@owner did the new rate limiter make it to prod yet? Mobile team wants to test against it.", true},
			},
		},
		{
			state: domain.JobStateClaimed, age: 40 * time.Minute, kind: domain.SourceKindMention,
			channelID: demoFrontend, channelName: "#frontend", mentioner: domain.User{ID: "1200000000000000005", Name: "Kanda"},
			repo: "acme/web", leaseExpiresIn: 22 * time.Minute,
			messages: []demoMsg{
				{"Kanda", 2 * time.Minute, "@owner the dark mode toggle on the settings page resets after a refresh", true},
			},
		},
		{
			state: domain.JobStateStalled, age: 26 * time.Hour, kind: domain.SourceKindMention,
			channelID: demoBackend, channelName: "#backend", mentioner: domain.User{ID: "1200000000000000006", Name: "Tee"},
			repo: "acme/api", expiryCount: 2,
			messages: []demoMsg{
				{"Tee", 90 * time.Second, "@owner the nightly export job has been timing out for two days, can you check?", true},
			},
		},
		{
			state: domain.JobStateDone, age: 30 * time.Hour, kind: domain.SourceKindMention,
			channelID: demoBackend, channelName: "#backend", mentioner: domain.User{ID: "1200000000000000007", Name: "Lek"},
			repo: "acme/api", category: "project_question",
			postedReply: "Pagination is cursor based: the `next_cursor` field in the response is the id of the last item. Pass it back as `?cursor=` to get the next page.",
			messages: []demoMsg{
				{"Lek", 100 * time.Second, "@owner how does pagination work on /v2/orders? the docs only mention page numbers", true},
			},
			result: &domain.Result{
				Category: "project_question", Confidence: 0.93,
				Summary:       "Answered from the handler code: /v2/orders uses cursor pagination, the docs are outdated.",
				DraftReply:    "Pagination on /v2/orders is cursor based. Pass the `next_cursor` from the response as `?cursor=`.",
				ApprovedReply: "Pagination is cursor based: the `next_cursor` field in the response is the id of the last item. Pass it back as `?cursor=` to get the next page.",
				Artifacts:     []domain.Artifact{{Kind: domain.ArtifactKindLink, Label: "orders handler", URL: "https://github.com/acme/api/blob/main/internal/orders/list.go"}},
			},
		},
		{
			state: domain.JobStateSkipped, age: 50 * time.Hour, kind: domain.SourceKindMention,
			channelID: demoFrontend, channelName: "#frontend", mentioner: domain.User{ID: "1200000000000000008", Name: "Bank"},
			repo: "acme/web", category: "other",
			skipReason: "Not a project task: asking where the team is having lunch.",
			messages: []demoMsg{
				{"Bank", 30 * time.Second, "@owner lunch at 12? the usual place?", true},
			},
		},
	}
}
