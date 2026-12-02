package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

// After a failed post the owner's edited text must come back in the job
// detail, and the list rows must carry the result's artifacts.
func TestJobs_FailedPostKeepsEditedReplyAndListShowsArtifacts(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	id := app.SeedJob(testkit.JobSeed{ChannelID: "chan-1", MessageID: "msg-1"})

	agent := app.MCP(app.CreateKey("agent"))
	var out api.ClaimJobOutput
	agent.CallInto("claim_job", map[string]any{}, &out)
	if out.Job == nil {
		t.Fatal("claim_job returned no job")
	}
	arts := []domain.Artifact{{Kind: domain.ArtifactKindBranch, Label: "fix/x"}}
	var st api.StateOutput
	agent.CallInto("submit_result", api.SubmitResultInput{
		LeaseID: out.Job.LeaseID, Category: "bug_fix", Confidence: 0.8, Summary: "fixed it",
		Artifacts: arts, DraftReply: "A fix is ready.",
	}, &st)

	app.Discord.FailPosts(context.DeadlineExceeded)
	res := o.Post("/api/jobs/"+id.String()+"/approve", api.ApproveJobRequest{Text: "Edited by owner"})
	if res.Status != http.StatusOK {
		t.Fatalf("approve = %d %s", res.Status, res.Body)
	}

	var detail api.JobDetail
	o.Get("/api/jobs/" + id.String()).JSON(&detail)
	if detail.PostError == "" || detail.Result == nil {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Result.ApprovedReply != "Edited by owner" || detail.Result.DraftReply != "A fix is ready." {
		t.Errorf("approved/draft = %q / %q", detail.Result.ApprovedReply, detail.Result.DraftReply)
	}

	var list api.JobListResponse
	o.Get("/api/jobs").JSON(&list)
	if len(list.Jobs) != 1 || len(list.Jobs[0].Artifacts) != 1 || list.Jobs[0].Artifacts[0].Label != "fix/x" {
		t.Errorf("list artifacts = %+v", list.Jobs)
	}
}
