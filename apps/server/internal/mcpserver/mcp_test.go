package mcpserver_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

func claim(t *testing.T, c *testkit.MCPClient) api.ClaimedJob {
	t.Helper()
	var out api.ClaimJobOutput
	c.CallInto("claim_job", map[string]any{}, &out)
	if out.Job == nil {
		t.Fatal("claim_job returned no job")
	}
	return *out.Job
}

func submit(lease domain.LeaseID, category string) api.SubmitResultInput {
	return api.SubmitResultInput{LeaseID: lease, Category: category, Confidence: 0.8, Summary: "fixed it",
		Artifacts: []domain.Artifact{{Kind: domain.ArtifactKindBranch, Label: "fix/x"}}, DraftReply: "A fix is ready."}
}

func TestAuthAndScopes(t *testing.T) {
	app := testkit.New(t)
	if _, err := app.TryMCP("rly_nope"); err == nil {
		t.Fatal("unknown key connected")
	}
	id := app.SeedJob(testkit.JobSeed{})

	readOnly := app.MCP(app.CreateKey("reader", domain.ScopeJobsRead))
	var job api.AgentJob
	readOnly.CallInto("get_job", api.GetJobInput{JobID: id}, &job)
	if msg := readOnly.CallError("claim_job", map[string]any{}); !strings.Contains(msg, "jobs:work") {
		t.Fatalf("claim with read scope: %q", msg)
	}

	workOnly := app.MCP(app.CreateKey("worker", domain.ScopeJobsWork))
	if msg := workOnly.CallError("get_job", api.GetJobInput{JobID: id}); !strings.Contains(msg, "jobs:read") {
		t.Fatalf("get_job with work scope: %q", msg)
	}
}

func TestClaimEmptyThenGetJobShape(t *testing.T) {
	app := testkit.New(t)
	c := app.MCP(app.CreateKey("agent"))
	var empty map[string]any
	c.CallInto("claim_job", map[string]any{}, &empty)
	if v, ok := empty["job"]; !ok || v != nil {
		t.Fatalf("empty claim = %v, want {job:null}", empty)
	}

	id := app.SeedJob(testkit.JobSeed{Repo: "acme/api", Links: []string{"https://example.com/x"}})
	app.SeedAttachment(id, "error.png", "image/png", []byte("png-bytes"))
	got := claim(t, c)
	if got.ID != id || got.LeaseID == "" || !got.LeaseExpiresAt.Equal(app.Clock.Now().Add(30*time.Minute)) {
		t.Fatalf("claimed = %+v", got)
	}

	var job api.AgentJob
	c.CallInto("get_job", api.GetJobInput{JobID: id}, &job)
	if job.State != domain.JobStateClaimed || job.Project == nil || job.Project.Repo != "acme/api" {
		t.Fatalf("job = %+v", job)
	}
	if job.UntrustedNotice != api.UntrustedNotice || !strings.Contains(job.Untrusted.TimelineMarkdown, "login page") ||
		len(job.Untrusted.Links) != 1 || len(job.Attachments) != 1 || job.Attachments[0].ID != "att_1" {
		t.Fatalf("job = %+v", job)
	}
	if len(job.Categories) != 3 || !strings.HasPrefix(job.Categories[0].Playbook, domain.SharedPlaybookRules) {
		t.Fatalf("categories = %+v", job.Categories)
	}

	res, err := c.Call("get_attachment", api.GetAttachmentInput{JobID: id, AttachmentID: "att_1"})
	if err != nil || res.IsError {
		t.Fatalf("get_attachment: %v %v", err, res)
	}
	img, ok := res.Content[0].(*mcp.ImageContent)
	if !ok || img.MIMEType != "image/png" || string(img.Data) != "png-bytes" {
		t.Fatalf("attachment content = %+v", res.Content[0])
	}
}

func TestAttachmentOfAnotherJobRejected(t *testing.T) {
	app := testkit.New(t)
	a := app.SeedJob(testkit.JobSeed{})
	b := app.SeedJob(testkit.JobSeed{})
	app.SeedAttachment(a, "a.png", "image/png", []byte("x"))
	c := app.MCP(app.CreateKey("agent"))
	if msg := c.CallError("get_attachment", api.GetAttachmentInput{JobID: b, AttachmentID: "att_1"}); !strings.Contains(msg, "no attachment") {
		t.Fatalf("cross-job attachment: %q", msg)
	}
}

func TestConcurrentClaimsGetOneJob(t *testing.T) {
	app := testkit.New(t)
	app.SeedJob(testkit.JobSeed{})
	key := app.CreateKey("agent")
	clients := []*testkit.MCPClient{app.MCP(key), app.MCP(key), app.MCP(key), app.MCP(key)}

	var wg sync.WaitGroup
	var mu sync.Mutex
	claimed := 0
	for _, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := c.Call("claim_job", map[string]any{})
			if err != nil || res.IsError {
				t.Errorf("claim_job: %v %v", err, res)
				return
			}
			if !strings.Contains(testkit.TextOf(res), `"job":null`) {
				mu.Lock()
				claimed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if claimed != 1 {
		t.Fatalf("%d clients got the job, want exactly 1", claimed)
	}
}

func TestOldestJobClaimedFirst(t *testing.T) {
	app := testkit.New(t)
	first := app.SeedJob(testkit.JobSeed{CreatedAt: app.Clock.Now().Add(-time.Hour)})
	app.SeedJob(testkit.JobSeed{})
	c := app.MCP(app.CreateKey("agent"))
	if got := claim(t, c); got.ID != first {
		t.Fatalf("claimed %d, want oldest %d", got.ID, first)
	}
}

func TestReportProgressExtendsLease(t *testing.T) {
	app := testkit.New(t)
	app.SeedJob(testkit.JobSeed{})
	c := app.MCP(app.CreateKey("agent"))
	lease := claim(t, c).LeaseID

	app.Clock.Advance(20 * time.Minute)
	var out api.ReportProgressOutput
	c.CallInto("report_progress", api.ReportProgressInput{LeaseID: lease, Note: "halfway"}, &out)
	if want := app.Clock.Now().Add(30 * time.Minute); !out.LeaseExpiresAt.Equal(want) {
		t.Fatalf("expiry %v, want %v", out.LeaseExpiresAt, want)
	}

	app.Clock.Advance(25 * time.Minute) // past the original expiry, inside the extended one
	if n, err := app.Svc.SweepLeases(context.Background()); err != nil || n != 0 {
		t.Fatalf("sweep handled %d, err %v", n, err)
	}
	c.CallInto("report_progress", api.ReportProgressInput{LeaseID: lease, Note: "still going"}, nil)
}

func TestLeaseExpiryRetriesThenStalls(t *testing.T) {
	app := testkit.New(t)
	id := app.SeedJob(testkit.JobSeed{})
	c := app.MCP(app.CreateKey("agent"))
	ctx := context.Background()

	first := claim(t, c)
	app.Clock.Advance(31 * time.Minute)
	if msg := c.CallError("report_progress", api.ReportProgressInput{LeaseID: first.LeaseID, Note: "late"}); !strings.Contains(msg, "lease") {
		t.Fatalf("expired lease accepted: %q", msg)
	}

	// The claim sweeps lazily: first expiry puts the job back, so it is claimable again.
	second := claim(t, c)
	if second.ID != id || second.LeaseID == first.LeaseID {
		t.Fatalf("second claim = %+v", second)
	}
	if msg := c.CallError("skip_job", api.SkipJobInput{LeaseID: first.LeaseID, Reason: "stale run"}); !strings.Contains(msg, "lease") {
		t.Fatalf("stale lease accepted: %q", msg)
	}

	app.Clock.Advance(31 * time.Minute)
	if n, err := app.Svc.SweepLeases(ctx); err != nil || n != 1 {
		t.Fatalf("sweep = %d, %v", n, err)
	}
	detail, err := app.Svc.GetJobDetail(ctx, id)
	if err != nil || detail.State != domain.JobStateStalled {
		t.Fatalf("state = %v, %v", detail.State, err)
	}
	if dms := app.Discord.DMs(); len(dms) != 1 || !strings.Contains(dms[0], app.Config.PublicURL+"/jobs/") {
		t.Fatalf("DMs = %q", dms)
	}

	// Owner requeues: the count resets, so the next expiry is a first expiry again.
	if _, err := app.Svc.RequeueJob(ctx, id); err != nil {
		t.Fatal(err)
	}
	claim(t, c)
	app.Clock.Advance(31 * time.Minute)
	_, _ = app.Svc.SweepLeases(ctx)
	if detail, _ := app.Svc.GetJobDetail(ctx, id); detail.State != domain.JobStatePending {
		t.Fatalf("after requeue and one expiry: %v", detail.State)
	}
}

func TestDecisionRoundTrip(t *testing.T) {
	app := testkit.New(t)
	id := app.SeedJob(testkit.JobSeed{})
	c := app.MCP(app.CreateKey("agent"))
	ctx := context.Background()

	lease := claim(t, c).LeaseID
	var st api.StateOutput
	c.CallInto("request_decision", api.RequestDecisionInput{LeaseID: lease, Question: "Which branch?", Options: []string{"main", "dev"}}, &st)
	if st.State != domain.JobStateNeedsDecision {
		t.Fatalf("state = %v", st.State)
	}
	if len(app.Discord.DMs()) != 1 {
		t.Fatalf("DMs = %q", app.Discord.DMs())
	}
	if msg := c.CallError("submit_result", submit(lease, "bug_fix")); !strings.Contains(msg, "lease") {
		t.Fatalf("lease still valid after request_decision: %q", msg)
	}

	detail, err := app.Svc.AnswerDecision(ctx, id, "dev")
	if err != nil || detail.State != domain.JobStatePending {
		t.Fatalf("answer: %v %v", detail.State, err)
	}
	claim(t, c)
	var job api.AgentJob
	c.CallInto("get_job", api.GetJobInput{JobID: id}, &job)
	if len(job.Decisions) != 1 || job.Decisions[0].Question != "Which branch?" || job.Decisions[0].Answer == nil || *job.Decisions[0].Answer != "dev" {
		t.Fatalf("decisions = %+v", job.Decisions)
	}
}

func TestSubmitResultValidationAndApproval(t *testing.T) {
	app := testkit.New(t)
	id := app.SeedJob(testkit.JobSeed{ChannelID: "chan-9", MessageID: "msg-42"})
	c := app.MCP(app.CreateKey("agent"))
	ctx := context.Background()
	lease := claim(t, c).LeaseID

	if msg := c.CallError("submit_result", submit(lease, "no_such_category")); !strings.Contains(msg, "category") {
		t.Fatalf("unknown category: %q", msg)
	}
	bad := submit(lease, "bug_fix")
	bad.Confidence = 1.5
	if msg := c.CallError("submit_result", bad); !strings.Contains(msg, "confidence") {
		t.Fatalf("confidence: %q", msg)
	}
	long := submit(lease, "bug_fix")
	long.DraftReply = strings.Repeat("x", 2001)
	if msg := c.CallError("submit_result", long); !strings.Contains(msg, "2000") {
		t.Fatalf("long draft: %q", msg)
	}

	var st api.StateOutput
	c.CallInto("submit_result", submit(lease, "bug_fix"), &st)
	if st.State != domain.JobStateAwaitingApproval || len(app.Discord.DMs()) != 1 {
		t.Fatalf("state %v, DMs %q", st.State, app.Discord.DMs())
	}
	if posts := app.Discord.Posts(); len(posts) != 0 {
		t.Fatalf("posted before approval: %+v", posts)
	}

	// A failed post stays pending with the error; the retry posts the same text.
	app.Discord.FailPosts(context.DeadlineExceeded)
	detail, err := app.Svc.ApproveJob(ctx, id, "Fixed, thanks!")
	if err != nil || detail.State != domain.JobStateAwaitingApproval || detail.PostError == "" {
		t.Fatalf("failed approve: %v %+v", err, detail)
	}
	if len(app.Discord.DMs()) != 2 {
		t.Fatalf("no DM for the post failure: %q", app.Discord.DMs())
	}
	app.Discord.FailPosts(nil)
	detail, err = app.Svc.RetryPost(ctx, id)
	if err != nil || detail.State != domain.JobStateDone || detail.PostError != "" || detail.PostedReply != "Fixed, thanks!" {
		t.Fatalf("retry: %v %+v", err, detail)
	}
	posts := app.Discord.Posts()
	last := posts[len(posts)-1]
	if last.ChannelID != "chan-9" || last.ReplyToMessageID != "msg-42" ||
		!strings.HasPrefix(last.Content, "-# ") || !strings.HasSuffix(last.Content, "\nFixed, thanks!") {
		t.Fatalf("post = %+v", last)
	}
	if _, err := app.Svc.ApproveJob(ctx, id, "again"); err == nil {
		t.Fatal("approved a done job")
	}
}

func TestCopyModeApprovesWithoutPosting(t *testing.T) {
	app := testkit.New(t)
	id := app.SeedJob(testkit.JobSeed{State: domain.JobStateAwaitingApproval, ChannelKind: domain.ChannelKindDM, ChannelID: "dm-1"})
	app.Discord.SetCannotPost("dm-1")
	detail, err := app.Svc.ApproveJob(context.Background(), id, "pasted by hand")
	if err != nil || detail.State != domain.JobStateDone || detail.PostedReply != "pasted by hand" {
		t.Fatalf("approve: %v %+v", err, detail)
	}
	if len(app.Discord.Posts()) != 0 {
		t.Fatalf("posted into an unpostable channel: %+v", app.Discord.Posts())
	}
}

func TestDiscard(t *testing.T) {
	app := testkit.New(t)
	app.SeedJob(testkit.JobSeed{})
	c := app.MCP(app.CreateKey("agent"))
	claimed := claim(t, c)
	c.CallInto("submit_result", submit(claimed.LeaseID, "bug_fix"), nil)
	detail, err := app.Svc.DiscardJob(context.Background(), claimed.ID)
	if err != nil || detail.State != domain.JobStateDiscarded || len(app.Discord.Posts()) != 0 {
		t.Fatalf("discard: %v %+v", err, detail)
	}
}

func TestSkipNeedsReasonAndNotifies(t *testing.T) {
	app := testkit.New(t)
	id := app.SeedJob(testkit.JobSeed{})
	c := app.MCP(app.CreateKey("agent"))
	lease := claim(t, c).LeaseID
	if msg := c.CallError("skip_job", api.SkipJobInput{LeaseID: lease}); !strings.Contains(msg, "reason") {
		t.Fatalf("skip without reason: %q", msg)
	}
	var st api.StateOutput
	c.CallInto("skip_job", api.SkipJobInput{LeaseID: lease, Reason: "just lunch chatter", Category: "other"}, &st)
	detail, _ := app.Svc.GetJobDetail(context.Background(), id)
	if st.State != domain.JobStateSkipped || detail.SkipReason != "just lunch chatter" {
		t.Fatalf("state %v detail %+v", st.State, detail)
	}
	if dms := app.Discord.DMs(); len(dms) != 1 || !strings.Contains(dms[0], "lunch chatter") {
		t.Fatalf("DMs = %q", dms)
	}
}

func TestDMFailureDoesNotFailStateChange(t *testing.T) {
	app := testkit.New(t)
	app.SeedJob(testkit.JobSeed{})
	app.Discord.FailDMs(context.DeadlineExceeded)
	c := app.MCP(app.CreateKey("agent"))
	lease := claim(t, c).LeaseID
	var st api.StateOutput
	c.CallInto("submit_result", submit(lease, "bug_fix"), &st)
	if st.State != domain.JobStateAwaitingApproval {
		t.Fatalf("state = %v", st.State)
	}
}

func TestRetentionPurge(t *testing.T) {
	app := testkit.New(t)
	ctx := context.Background()
	old := app.SeedJob(testkit.JobSeed{State: domain.JobStateSkipped, CreatedAt: app.Clock.Now().Add(-60 * 24 * time.Hour)})
	att := app.SeedAttachment(old, "old.png", "image/png", []byte("x"))
	recent := app.SeedJob(testkit.JobSeed{State: domain.JobStateSkipped})
	open := app.SeedJob(testkit.JobSeed{State: domain.JobStateAwaitingApproval, CreatedAt: app.Clock.Now().Add(-60 * 24 * time.Hour)})
	for id, ago := range map[domain.JobID]time.Duration{old: 45 * 24 * time.Hour, recent: time.Hour} {
		if _, err := app.Store.DB.Exec(`UPDATE jobs SET finished_at = ? WHERE id = ?`, app.Clock.Now().Add(-ago).UnixMilli(), int64(id)); err != nil {
			t.Fatal(err)
		}
	}

	n, err := app.Svc.PurgeRetention(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purged %d, %v", n, err)
	}
	d, _ := app.Svc.GetJobDetail(ctx, old)
	if !d.Purged || d.TimelineMarkdown != "" || d.Mentioner.Name != "Somchai" || d.Source.URL == "" {
		t.Fatalf("old job = %+v", d)
	}
	if _, err := app.Svc.GetAttachment(ctx, old, att); err == nil {
		t.Fatal("attachment survived the purge")
	}
	for _, id := range []domain.JobID{recent, open} {
		if d, _ := app.Svc.GetJobDetail(ctx, id); d.Purged || d.TimelineMarkdown == "" {
			t.Fatalf("job %d purged: %+v", id, d)
		}
	}
}

func TestListJobsAndStatus(t *testing.T) {
	app := testkit.New(t)
	ctx := context.Background()
	app.SeedJob(testkit.JobSeed{State: domain.JobStatePending})
	waiting := app.SeedJob(testkit.JobSeed{State: domain.JobStateAwaitingApproval})
	stalled := app.SeedJob(testkit.JobSeed{State: domain.JobStateStalled})

	list, err := app.Svc.ListJobs(ctx, api.JobListRequest{State: "awaiting_approval,needs_decision,awaiting_project,stalled"})
	if err != nil || len(list.Jobs) != 2 || list.Jobs[0].ID != stalled || list.Jobs[1].ID != waiting {
		t.Fatalf("pending list = %+v, %v", list, err)
	}
	all, _ := app.Svc.ListJobs(ctx, api.JobListRequest{Limit: 2})
	if len(all.Jobs) != 2 || all.NextBeforeID == nil {
		t.Fatalf("history page = %+v", all)
	}
	if _, err := app.Svc.ListJobs(ctx, api.JobListRequest{State: "bogus"}); err == nil {
		t.Fatal("unknown state accepted")
	}
	st, _ := app.Svc.JobStatus(ctx)
	if st.AwaitingApproval != 1 || st.Stalled != 1 {
		t.Fatalf("status = %+v", st)
	}
}

func TestSeedDemoIsIdempotent(t *testing.T) {
	app := testkit.New(t)
	ctx := context.Background()
	for range 2 {
		if err := app.Svc.SeedDemo(ctx); err != nil {
			t.Fatal(err)
		}
	}
	all, err := app.Svc.ListJobs(ctx, api.JobListRequest{})
	if err != nil || len(all.Jobs) != 8 {
		t.Fatalf("demo jobs = %d, %v", len(all.Jobs), err)
	}
}
