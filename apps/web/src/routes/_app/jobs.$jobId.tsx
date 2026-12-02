import { Button } from "@relay/ui/components/button";
import { useQuery } from "@tanstack/react-query";
import { Link, createFileRoute } from "@tanstack/react-router";
import { ArrowLeft, ExternalLink, FileQuestion } from "lucide-react";

import { JobActions } from "@/components/job/actions";
import { Conversation } from "@/components/job/conversation";
import { ResultPanel } from "@/components/job/result-panel";
import { JobStateBadge } from "@/components/job-state-badge";
import { Page } from "@/components/page";
import { EmptyState, ErrorState, LoadingState } from "@/components/states";
import { ApiError } from "@/lib/api";
import type { JobDetail } from "@/lib/api-types.gen";
import { formatDateTime, humanize, timeAgo } from "@/lib/format";
import { jobQuery, POLL_MS } from "@/lib/queries";

export const Route = createFileRoute("/_app/jobs/$jobId")({
  component: JobDetailPage,
});

const BACK = (
  <Button variant="ghost" className="h-10 rounded-xl" render={<Link to="/" />}>
    <ArrowLeft data-icon="inline-start" />
    Pending
  </Button>
);

function JobDetailPage() {
  const { jobId } = Route.useParams();
  const id = Number(jobId);
  const {
    data: job,
    error,
    isPending,
    refetch,
  } = useQuery({
    ...jobQuery(id),
    enabled: Number.isInteger(id) && id > 0,
    // Keep an open job fresh while the agent or Discord is still changing it.
    refetchInterval: (q) =>
      q.state.data && ["pending", "claimed", "awaiting_project"].includes(q.state.data.state)
        ? POLL_MS
        : false,
  });

  if (!Number.isInteger(id) || id <= 0 || (error instanceof ApiError && error.status === 404)) {
    return (
      <Page title="Job not found" actions={BACK}>
        <EmptyState
          icon={FileQuestion}
          title={`No job #${jobId}`}
          description="It may never have existed, or it was removed."
        />
      </Page>
    );
  }

  if (isPending) {
    return (
      <Page title="Job" description={`#${jobId}`} actions={BACK}>
        <LoadingState className="p-0" />
      </Page>
    );
  }
  if (!job) {
    return (
      <Page title="Job" description={`#${jobId}`} actions={BACK}>
        <ErrorState error={error} onRetry={() => refetch()} />
      </Page>
    );
  }

  return (
    <Page title={`Job #${job.id}`} actions={BACK}>
      <Summary job={job} />
      {job.result && job.state !== "needs_decision" && <ResultPanel result={job.result} />}
      <JobActions job={job} />
      <Conversation job={job} />
      <PastDecisions job={job} />
      <Activity job={job} />
    </Page>
  );
}

function Summary({ job }: { job: JobDetail }) {
  return (
    <section className="bg-card flex flex-col gap-3 rounded-2xl border p-4" aria-label="Summary">
      <div className="flex flex-wrap items-center gap-2">
        <JobStateBadge state={job.state} />
        {job.category && (
          <span className="text-muted-foreground text-[length:var(--text-meta)]">
            {humanize(job.category)}
          </span>
        )}
        <span className="text-muted-foreground ml-auto text-[length:var(--text-meta)]">
          {timeAgo(job.created_at)}
        </span>
      </div>

      <div className="flex flex-col gap-0.5">
        <p className="text-base font-medium [overflow-wrap:anywhere]">
          {job.mentioner.name}
          <span className="text-muted-foreground font-normal">
            {job.source.kind === "send_to_agent" ? " sent from " : " mentioned you in "}
            {job.source.channel_name || (job.source.channel_kind === "dm" ? "a DM" : "a channel")}
          </span>
        </p>
        {job.project_repo && (
          <p className="text-muted-foreground font-mono text-[length:var(--text-meta)]">
            {job.project_repo}
          </p>
        )}
      </div>

      {job.skip_reason && (
        <p className="text-muted-foreground text-sm [overflow-wrap:anywhere]">
          <span className="font-medium">Reason: </span>
          {job.skip_reason}
        </p>
      )}
      {job.lease_expires_at && job.state === "claimed" && (
        <p className="text-muted-foreground text-[length:var(--text-meta)]">
          The agent holds this job until {formatDateTime(job.lease_expires_at)}.
        </p>
      )}

      <div className="flex flex-wrap items-center gap-2">
        {job.source.url && (
          <Button
            variant="outline"
            className="h-10 rounded-xl"
            render={<a href={job.source.url} target="_blank" rel="noopener noreferrer" />}
          >
            Open in Discord
            <ExternalLink data-icon="inline-end" />
          </Button>
        )}
        {job.previous_job_id !== null && (
          <Button
            variant="ghost"
            className="h-10 rounded-xl"
            render={<Link to="/jobs/$jobId" params={{ jobId: String(job.previous_job_id) }} />}
          >
            Earlier job #{job.previous_job_id}
          </Button>
        )}
      </div>
    </section>
  );
}

function PastDecisions({ job }: { job: JobDetail }) {
  const answered = job.decisions.filter((d) => d.answer !== null);
  if (answered.length === 0) return null;
  return (
    <section
      aria-labelledby="decisions-heading"
      className="flex flex-col gap-3 rounded-2xl border p-4"
    >
      <h2 id="decisions-heading" className="text-sm font-semibold">
        Your earlier answers
      </h2>
      <ul className="flex flex-col gap-3 text-sm">
        {answered.map((d) => (
          <li key={d.id} className="flex flex-col gap-0.5">
            <p className="text-muted-foreground [overflow-wrap:anywhere]">{d.question}</p>
            <p className="font-medium [overflow-wrap:anywhere]">{d.answer}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Activity({ job }: { job: JobDetail }) {
  const events: { at: string; label: string }[] = [
    { at: job.created_at, label: "Mention received" },
  ];
  for (const u of job.updates) events.push({ at: u.at, label: `Follow-up from ${u.author.name}` });
  for (const d of job.decisions) {
    events.push({ at: d.created_at, label: "Agent asked a question" });
    if (d.answered_at) events.push({ at: d.answered_at, label: "You answered" });
  }
  if (job.result) events.push({ at: job.result.created_at, label: "Agent submitted a result" });
  if (job.posted_at) events.push({ at: job.posted_at, label: "Reply posted to Discord" });
  events.sort((a, b) => new Date(a.at).getTime() - new Date(b.at).getTime());
  const last = events.at(-1);
  if (last && new Date(job.updated_at) > new Date(last.at)) {
    events.push({ at: job.updated_at, label: `Last change (${job.state.replaceAll("_", " ")})` });
  }

  return (
    <section
      aria-labelledby="activity-heading"
      className="flex flex-col gap-3 rounded-2xl border p-4"
    >
      <h2 id="activity-heading" className="text-sm font-semibold">
        Activity
      </h2>
      <ol className="border-border relative ml-1.5 flex flex-col gap-3 border-l pl-4">
        {events.map((e, i) => (
          <li key={`${e.at}-${i}`} className="relative text-sm">
            <span className="bg-primary absolute top-1.5 -left-[21px] size-2 rounded-full" />
            <p>{e.label}</p>
            <time
              dateTime={e.at}
              className="text-muted-foreground text-[length:var(--text-meta)] tabular-nums"
            >
              {formatDateTime(e.at)}
            </time>
          </li>
        ))}
      </ol>
    </section>
  );
}
