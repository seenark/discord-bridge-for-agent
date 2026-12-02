package discordside_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/discordside"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

var somchai = testkit.Author("user-1", "Somchai")
var malee = testkit.Author("user-2", "Malee")

// newApp boots an app with #backend (chan-1) mapped to acme/api.
func newApp(t *testing.T) *testkit.App {
	t.Helper()
	app := testkit.New(t)
	app.MapChannel("chan-1", "acme/api")
	app.Channel("chan-1", "backend", "")
	return app
}

func advance(app *testkit.App, d time.Duration) { app.Clock.Advance(d) }

func TestMentionBecomesJobAfterDebounce(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "<@owner> the login page is broken", testkit.MentionsOwner)

	advance(app, 59*time.Second)
	if n := len(app.Jobs()); n != 0 {
		t.Fatalf("job created before the debounce elapsed: %d", n)
	}
	advance(app, time.Second)

	jobs := app.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("want 1 job, got %d", len(jobs))
	}
	j := jobs[0]
	if j.State != domain.JobStatePending || j.ProjectRepo != "acme/api" {
		t.Errorf("state=%s repo=%q, want pending acme/api", j.State, j.ProjectRepo)
	}
	if j.Source.Kind != domain.SourceKindMention || j.Source.ChannelID != "chan-1" || j.Source.ChannelName != "#backend" {
		t.Errorf("source = %+v", j.Source)
	}
	if j.Mentioner.ID != "user-1" || j.Mentioner.Name != "Somchai" {
		t.Errorf("mentioner = %+v", j.Mentioner)
	}
	d := app.JobDetail(j.ID)
	for _, want := range []string{"Somchai", "the login page is broken", "[mention]"} {
		if !strings.Contains(d.TimelineMarkdown, want) {
			t.Errorf("timeline missing %q:\n%s", want, d.TimelineMarkdown)
		}
	}
}

func TestMentionRules(t *testing.T) {
	cases := []struct {
		name   string
		author domain.DiscordAuthor
		mods   []func(*domain.DiscordMessage)
		want   int
	}{
		{"user mention", somchai, []func(*domain.DiscordMessage){testkit.MentionsOwner}, 1},
		{"role the owner holds", somchai, []func(*domain.DiscordMessage){testkit.MentionsRole("role-owner")}, 1},
		{"role the owner does not hold", somchai, []func(*domain.DiscordMessage){testkit.MentionsRole("role-other")}, 0},
		{"everyone and here", somchai, []func(*domain.DiscordMessage){func(m *domain.DiscordMessage) { m.MentionEveryone = true }}, 0},
		{"everyone plus an explicit mention", somchai, []func(*domain.DiscordMessage){
			func(m *domain.DiscordMessage) { m.MentionEveryone = true }, testkit.MentionsOwner}, 1},
		{"bot author", domain.DiscordAuthor{ID: "bot-1", Name: "Bot", Bot: true}, []func(*domain.DiscordMessage){testkit.MentionsOwner}, 0},
		{"the owner themself", testkit.Author(testkit.DefaultOwnerID, "Owner"), []func(*domain.DiscordMessage){testkit.MentionsOwner}, 0},
		{"no mention", somchai, nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app := newApp(t)
			app.Discord.SetOwnerRoles(testkit.DefaultGuildID, "role-owner")
			app.Deliver("chan-1", c.author, "hello", c.mods...)
			advance(app, 10*time.Minute)
			if got := len(app.Jobs()); got != c.want {
				t.Fatalf("jobs = %d, want %d", got, c.want)
			}
		})
	}
}

func TestUnmappedChannelIsIgnored(t *testing.T) {
	app := newApp(t)
	app.Channel("chan-social", "random", "")
	app.Deliver("chan-social", somchai, "hey", testkit.MentionsOwner)
	advance(app, 10*time.Minute)
	if got := len(app.Jobs()); got != 0 {
		t.Fatalf("unmapped channel produced %d jobs", got)
	}
}

func TestThreadUsesParentMapping(t *testing.T) {
	app := newApp(t)
	app.Channel("thread-1", "crash on save", "chan-1")
	app.Deliver("thread-1", somchai, "it crashes", testkit.MentionsOwner)
	advance(app, time.Minute)

	jobs := app.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("want 1 job, got %d", len(jobs))
	}
	if jobs[0].ProjectRepo != "acme/api" || jobs[0].Source.ChannelID != "thread-1" || jobs[0].State != domain.JobStatePending {
		t.Errorf("job = %+v", jobs[0])
	}
}

func TestPausedIgnoresMentionsAndAudits(t *testing.T) {
	app := newApp(t)
	if _, err := app.Svc.SetPaused(context.Background(), domain.OwnerActor, true); err != nil {
		t.Fatal(err)
	}
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, 10*time.Minute)

	if got := len(app.Jobs()); got != 0 {
		t.Fatalf("paused Relay created %d jobs", got)
	}
	found := false
	for _, e := range app.AuditActions() {
		found = found || e.Action == domain.AuditActionPausedIgnore
	}
	if !found {
		t.Error("no paused_ignored audit entry")
	}
}

func TestDebounceRestartsOnMentionerMessages(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, 40*time.Second)
	app.Deliver("chan-1", somchai, "and a screenshot of the error")
	advance(app, 40*time.Second) // 80s after the mention, 40s after the last message
	if n := len(app.Jobs()); n != 0 {
		t.Fatalf("job created while the mentioner was still posting: %d", n)
	}
	advance(app, 20*time.Second)

	jobs := app.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("want 1 job, got %d", len(jobs))
	}
	if d := app.JobDetail(jobs[0].ID); !strings.Contains(d.TimelineMarkdown, "screenshot of the error") {
		t.Errorf("timeline lost the later message:\n%s", d.TimelineMarkdown)
	}
}

func TestMessagesFromOthersDoNotRestartDebounce(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, 50*time.Second)
	app.Deliver("chan-1", malee, "chatter")
	advance(app, 10*time.Second)
	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestTypingExtendsTheWindow(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, 55*time.Second)
	app.Emit(discordside.TypingStart{ChannelID: "chan-1", GuildID: testkit.DefaultGuildID, UserID: "user-1"})

	advance(app, 9*time.Second) // 64s: past the debounce, inside the 10s typing extension
	if n := len(app.Jobs()); n != 0 {
		t.Fatalf("job created while the mentioner was typing: %d", n)
	}
	advance(app, time.Second)
	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d after typing stopped, want 1", n)
	}
}

func TestTypingByOthersIsIgnored(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, 55*time.Second)
	app.Emit(discordside.TypingStart{ChannelID: "chan-1", GuildID: testkit.DefaultGuildID, UserID: "user-2"})
	advance(app, 5*time.Second)
	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestHardCapEndsAChattyWindow(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	for range 5 { // t = 250s: every message restarts the window
		advance(app, 50*time.Second)
		app.Deliver("chan-1", somchai, "more")
	}
	if n := len(app.Jobs()); n != 0 {
		t.Fatalf("job created before the hard cap: %d", n)
	}
	advance(app, 50*time.Second) // t = 300s
	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d at the hard cap, want 1", n)
	}
}

func TestTwoMentionersGetTwoJobsSharingTheTimeline(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "login is broken", testkit.MentionsOwner)
	advance(app, 10*time.Second)
	app.Deliver("chan-1", malee, "signup is broken too", testkit.MentionsOwner)
	advance(app, 2*time.Minute)

	jobs := app.Jobs()
	if len(jobs) != 2 {
		t.Fatalf("want 2 jobs, got %d", len(jobs))
	}
	if jobs[0].Mentioner.ID == jobs[1].Mentioner.ID {
		t.Fatalf("both jobs belong to %s", jobs[0].Mentioner.ID)
	}
	for _, j := range jobs {
		tl := app.JobDetail(j.ID).TimelineMarkdown
		if !strings.Contains(tl, "login is broken") || !strings.Contains(tl, "signup is broken too") {
			t.Errorf("job %d timeline should hold both conversations:\n%s", j.ID, tl)
		}
	}
}

func TestDuplicateDeliveryCreatesOneJob(t *testing.T) {
	app := newApp(t)
	m := app.Say("chan-1", somchai, "ping", testkit.MentionsOwner)
	app.Emit(discordside.MessageCreate{Message: m})
	app.Emit(discordside.MessageCreate{Message: m}) // gateway resend inside the window
	advance(app, time.Minute)
	app.Emit(discordside.MessageCreate{Message: m}) // gateway resend after the job exists
	advance(app, 11*time.Minute)

	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestEditsBeforeTheWindowClosesAreInTheTimeline(t *testing.T) {
	app := newApp(t)
	m := app.Deliver("chan-1", somchai, "the lgoin page is broken", testkit.MentionsOwner)
	app.Discord.EditMessage("chan-1", m.ID, "the login page is broken")
	advance(app, time.Minute)

	tl := app.JobDetail(app.Jobs()[0].ID).TimelineMarkdown
	if !strings.Contains(tl, "the login page is broken") || strings.Contains(tl, "lgoin") {
		t.Errorf("timeline does not reflect the edit:\n%s", tl)
	}
}

func TestTimelineHasContextBeforeTheMentionAndTheReplyChain(t *testing.T) {
	app := newApp(t)
	if _, err := app.Svc.UpdateSettings(context.Background(), domain.OwnerActor, func() domain.Settings {
		s, _ := app.Svc.Settings(context.Background())
		s.TimelineSize = 1
		return s
	}()); err != nil {
		t.Fatal(err)
	}
	old := app.Say("chan-1", malee, "the export button does nothing")
	app.Say("chan-1", malee, "unrelated filler")
	app.Deliver("chan-1", somchai, "same here", testkit.MentionsOwner, func(m *domain.DiscordMessage) {
		m.ReferencedMessageID = old.ID
	})
	advance(app, time.Minute)

	tl := app.JobDetail(app.Jobs()[0].ID).TimelineMarkdown
	if !strings.Contains(tl, "the export button does nothing") {
		t.Errorf("reply chain missing:\n%s", tl)
	}
	if strings.Contains(tl, "unrelated filler") {
		t.Errorf("timeline size not honoured:\n%s", tl)
	}
}

func TestPlaceholdersAndLinksInTheTimeline(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "see https://example.com/issue/1 please", testkit.MentionsOwner,
		app.WithAttachment("error.png", "image/png", []byte("png-bytes")),
		func(m *domain.DiscordMessage) {
			m.Embeds = append(m.Embeds, domain.DiscordEmbed{URL: "https://example.com/embed", Title: "Embed"})
		})
	advance(app, time.Minute)

	d := app.JobDetail(app.Jobs()[0].ID)
	for _, want := range []string{"[attachment: error.png", "[embed: Embed"} {
		if !strings.Contains(d.TimelineMarkdown, want) {
			t.Errorf("timeline missing %q:\n%s", want, d.TimelineMarkdown)
		}
	}
	if len(d.Links) != 2 || d.Links[0] != "https://example.com/issue/1" || d.Links[1] != "https://example.com/embed" {
		t.Errorf("links = %v", d.Links)
	}
}

func TestAttachmentsAreStoredWithTheJob(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "see screenshot", testkit.MentionsOwner,
		app.WithAttachment("error.png", "image/png", []byte("png-bytes")))
	advance(app, time.Minute)

	d := app.JobDetail(app.Jobs()[0].ID)
	if len(d.Attachments) != 1 || d.Attachments[0].Filename != "error.png" || d.Attachments[0].ContentType != "image/png" {
		t.Fatalf("attachments = %+v", d.Attachments)
	}
	r := app.LoginOwner().Get(d.Attachments[0].URL)
	if r.Status != 200 || string(r.Body) != "png-bytes" {
		t.Errorf("attachment fetch: %d %q", r.Status, r.Body)
	}
}

func TestFollowUpIsAppendedWhileTheJobIsOpen(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, time.Minute)
	advance(app, 2*time.Minute)

	app.Deliver("chan-1", somchai, "oh, and also the logout button", app.WithAttachment("two.png", "image/png", []byte("two")))
	app.Deliver("chan-1", somchai, "another ping", testkit.MentionsOwner)
	advance(app, 5*time.Minute)

	jobs := app.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want 1 (follow-ups append)", len(jobs))
	}
	d := app.JobDetail(jobs[0].ID)
	if len(d.Updates) != 2 || !strings.Contains(d.Updates[0].Markdown, "logout button") {
		t.Fatalf("updates = %+v", d.Updates)
	}
	if len(d.Attachments) != 1 || d.Attachments[0].UpdateID == nil {
		t.Errorf("follow-up attachment not linked to the update: %+v", d.Attachments)
	}
}

func TestFollowUpAfterFinishBecomesLinkedJob(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, time.Minute)
	first := app.Jobs()[0]
	// Finish the first job directly: this test is about intake, not approval.
	if _, err := app.Store.DB.Exec(`UPDATE jobs SET state = 'done', finished_at = updated_at WHERE id = ?`, int64(first.ID)); err != nil {
		t.Fatal(err)
	}

	advance(app, 2*time.Minute)
	app.Deliver("chan-1", somchai, "one more thing", testkit.MentionsOwner)
	advance(app, time.Minute)

	jobs := app.Jobs()
	if len(jobs) != 2 {
		t.Fatalf("jobs = %d, want 2", len(jobs))
	}
	second := jobs[1]
	if second.PreviousJobID == nil || *second.PreviousJobID != first.ID || second.State != domain.JobStatePending {
		t.Errorf("second job = %+v, want pending and linked to %d", second, first.ID)
	}
}

func TestMessageWithoutMentionAfterFinishIsIgnored(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, time.Minute)
	if _, err := app.Store.DB.Exec(`UPDATE jobs SET state = 'done', finished_at = updated_at`); err != nil {
		t.Fatal(err)
	}
	app.Deliver("chan-1", somchai, "thanks")
	advance(app, 5*time.Minute)
	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestMentionAfterTheFollowUpWindowIsAnUnlinkedJob(t *testing.T) {
	app := newApp(t)
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, time.Minute)
	advance(app, 11*time.Minute)
	app.Deliver("chan-1", somchai, "new topic", testkit.MentionsOwner)
	advance(app, time.Minute)

	jobs := app.Jobs()
	if len(jobs) != 2 || jobs[1].PreviousJobID != nil {
		t.Fatalf("jobs = %+v, want two unlinked jobs", jobs)
	}
}

// ---- Send to Agent and slash commands ---------------------------------

func TestSendToAgentOwnerOnly(t *testing.T) {
	app := newApp(t)
	target := app.Say("chan-1", malee, "please look at this")
	ev := app.Interaction(discordside.InteractionSendToAgent, "user-1")
	ev.Channel = domain.DiscordChannel{ID: "chan-1", GuildID: testkit.DefaultGuildID, Kind: domain.ChannelKindGuild}
	ev.Target = &target
	app.Emit(ev)

	if n := len(app.Jobs()); n != 0 {
		t.Fatalf("a non-owner created %d jobs", n)
	}
	eph := app.Discord.Ephemerals()
	if len(eph) != 1 || eph[0].Ref != ev.Ref || !strings.Contains(strings.ToLower(eph[0].Content), "owner") {
		t.Fatalf("ephemerals = %+v", eph)
	}
}

func TestSendToAgentInMappedChannelIsPending(t *testing.T) {
	app := newApp(t)
	target := app.Say("chan-1", malee, "please look at https://example.com/x", app.WithAttachment("a.png", "image/png", []byte("a")))
	ev := app.Interaction(discordside.InteractionSendToAgent, testkit.DefaultOwnerID)
	ev.Channel = domain.DiscordChannel{ID: "chan-1", GuildID: testkit.DefaultGuildID, Name: "backend", Kind: domain.ChannelKindGuild}
	ev.Target = &target
	app.Emit(ev)

	jobs := app.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want 1", len(jobs))
	}
	j := jobs[0]
	if j.State != domain.JobStatePending || j.ProjectRepo != "acme/api" ||
		j.Source.Kind != domain.SourceKindSendToAgent || j.Source.ChannelKind != domain.ChannelKindGuild ||
		j.Mentioner.ID != "user-2" {
		t.Errorf("job = %+v", j)
	}
	d := app.JobDetail(j.ID)
	if !d.CanPost || len(d.Attachments) != 1 || !strings.Contains(d.TimelineMarkdown, "please look at") {
		t.Errorf("detail = %+v", d)
	}
	eph := app.Discord.Ephemerals()
	if len(eph) != 1 || !strings.Contains(eph[0].Content, "#"+j.ID.String()) {
		t.Errorf("confirmation = %+v", eph)
	}
}

func TestSendToAgentFromDMAwaitsProject(t *testing.T) {
	app := newApp(t)
	target := domain.DiscordMessage{
		ID: app.Discord.NewID(), ChannelID: "dm-1", Author: malee, Content: "can you check this", Timestamp: app.Clock.Now(),
	}
	app.Discord.SetCannotPost("dm-1")
	ev := app.Interaction(discordside.InteractionSendToAgent, testkit.DefaultOwnerID)
	ev.Channel = domain.DiscordChannel{ID: "dm-1", Kind: domain.ChannelKindDM}
	ev.Target = &target
	app.Emit(ev)

	jobs := app.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want 1", len(jobs))
	}
	if jobs[0].State != domain.JobStateAwaitingProject || jobs[0].Source.ChannelKind != domain.ChannelKindDM || jobs[0].ProjectRepo != "" {
		t.Errorf("job = %+v", jobs[0])
	}
	if app.JobDetail(jobs[0].ID).CanPost {
		t.Error("a DM job must not offer posting")
	}
}

func TestSendToAgentInUnmappedGuildChannelAwaitsProject(t *testing.T) {
	app := newApp(t)
	app.Channel("chan-social", "random", "")
	target := app.Say("chan-social", malee, "bug?")
	ev := app.Interaction(discordside.InteractionSendToAgent, testkit.DefaultOwnerID)
	ev.Channel = domain.DiscordChannel{ID: "chan-social", GuildID: testkit.DefaultGuildID, Kind: domain.ChannelKindGuild}
	ev.Target = &target
	app.Emit(ev)

	jobs := app.Jobs()
	if len(jobs) != 1 || jobs[0].State != domain.JobStateAwaitingProject {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestSendToAgentTwiceCreatesOneJob(t *testing.T) {
	app := newApp(t)
	target := app.Say("chan-1", malee, "look")
	for range 2 {
		ev := app.Interaction(discordside.InteractionSendToAgent, testkit.DefaultOwnerID)
		ev.Channel = domain.DiscordChannel{ID: "chan-1", GuildID: testkit.DefaultGuildID, Kind: domain.ChannelKindGuild}
		ev.Target = &target
		app.Emit(ev)
	}
	if n := len(app.Jobs()); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestPauseCommandTogglesAndIsOwnerOnly(t *testing.T) {
	app := newApp(t)
	pausedNow := func() bool {
		st, err := app.Svc.Settings(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return st.Paused
	}

	app.Emit(app.Interaction(discordside.InteractionPause, "user-1"))
	if pausedNow() {
		t.Fatal("a non-owner paused Relay")
	}

	app.Emit(app.Interaction(discordside.InteractionPause, testkit.DefaultOwnerID))
	if !pausedNow() {
		t.Fatal("/pause did not pause")
	}
	app.Deliver("chan-1", somchai, "ping", testkit.MentionsOwner)
	advance(app, 10*time.Minute)
	if n := len(app.Jobs()); n != 0 {
		t.Fatalf("paused via /pause but %d jobs were created", n)
	}

	app.Emit(app.Interaction(discordside.InteractionPause, testkit.DefaultOwnerID))
	if pausedNow() {
		t.Fatal("second /pause did not resume")
	}

	audited := false
	for _, e := range app.AuditActions() {
		audited = audited || e.Action == domain.AuditActionPause
	}
	if !audited {
		t.Error("/pause was not audited")
	}
}

func TestStatusCommandReportsCountsOwnerOnly(t *testing.T) {
	app := newApp(t)
	app.SeedJob(testkit.JobSeed{State: domain.JobStateAwaitingApproval})
	app.SeedJob(testkit.JobSeed{State: domain.JobStateAwaitingApproval})
	app.SeedJob(testkit.JobSeed{State: domain.JobStateStalled})

	app.Emit(app.Interaction(discordside.InteractionStatus, "user-1"))
	app.Emit(app.Interaction(discordside.InteractionStatus, testkit.DefaultOwnerID))

	eph := app.Discord.Ephemerals()
	if len(eph) != 2 {
		t.Fatalf("ephemerals = %+v", eph)
	}
	if strings.Contains(eph[0].Content, "Stalled") {
		t.Errorf("non-owner saw status: %q", eph[0].Content)
	}
	for _, want := range []string{"Awaiting approval: 2", "Stalled: 1", "running"} {
		if !strings.Contains(eph[1].Content, want) {
			t.Errorf("status %q missing %q", eph[1].Content, want)
		}
	}
}
