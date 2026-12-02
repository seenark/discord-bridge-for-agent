import { cn } from "@relay/ui/lib/utils";
import { Link } from "@tanstack/react-router";
import { ExternalLink, Hash } from "lucide-react";

import { ArtifactChip } from "@/components/job/result-panel";
import { JobStateBadge } from "@/components/job-state-badge";
import type { JobSummary } from "@/lib/api-types.gen";
import { humanize, timeAgo } from "@/lib/format";

/** The one-line story of a job: the thing the owner most needs to read first. */
function snippet(job: JobSummary): { label?: string; text: string; tone?: "error" } | null {
  if (job.post_error) return { label: "Post failed", text: job.post_error, tone: "error" };
  if (job.state === "needs_decision" && job.question)
    return { label: "Question", text: job.question };
  if (job.summary) return { text: job.summary };
  if (job.skip_reason) return { label: "Reason", text: job.skip_reason };
  return null;
}

export function JobRow({ job, className }: { job: JobSummary; className?: string }) {
  const note = snippet(job);
  return (
    <li
      className={cn(
        "bg-card relative flex flex-col gap-2 rounded-2xl border p-4 transition-[transform,box-shadow] hover:-translate-y-0.5 hover:shadow-sm active:scale-[0.995]",
        className,
      )}
    >
      <div className="flex items-center gap-2">
        <JobStateBadge state={job.state} />
        {job.category && (
          <span className="text-muted-foreground text-[length:var(--text-meta)]">
            {humanize(job.category)}
          </span>
        )}
        <span className="text-muted-foreground ml-auto flex items-center gap-0.5 text-[length:var(--text-meta)] tabular-nums">
          <Hash className="size-3" />
          {job.id}
          <span className="px-1">·</span>
          <time dateTime={job.created_at}>{timeAgo(job.created_at)}</time>
        </span>
      </div>

      <Link
        to="/jobs/$jobId"
        params={{ jobId: String(job.id) }}
        className="font-medium after:absolute after:inset-0 after:rounded-2xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring"
      >
        <span className="[overflow-wrap:anywhere]">{job.mentioner.name}</span>
        <span className="text-muted-foreground font-normal">
          {" "}
          in {job.source.channel_name || "a channel"}
        </span>
      </Link>

      {note && (
        <p
          className={cn(
            "line-clamp-2 text-[length:var(--text-meta)] [overflow-wrap:anywhere]",
            note.tone === "error" ? "text-destructive" : "text-muted-foreground",
          )}
        >
          {note.label && <span className="font-medium">{note.label}: </span>}
          {note.text}
        </p>
      )}

      {job.artifacts.length > 0 && (
        <ul className="relative z-10 flex flex-wrap gap-2" aria-label="Artifacts">
          {job.artifacts.map((a, i) => (
            <li key={`${a.kind}-${a.url ?? a.label}-${i}`} className="max-w-full">
              <ArtifactChip artifact={a} />
            </li>
          ))}
        </ul>
      )}

      <div className="text-muted-foreground flex items-center gap-3 text-[length:var(--text-meta)]">
        {job.project_repo && <span className="truncate font-mono">{job.project_repo}</span>}
        {job.source.url && (
          <a
            href={job.source.url}
            target="_blank"
            rel="noopener noreferrer"
            className="hover:text-foreground relative z-10 ml-auto inline-flex shrink-0 items-center gap-1 underline-offset-2 hover:underline"
          >
            Discord
            <ExternalLink className="size-3" />
          </a>
        )}
      </div>
    </li>
  );
}
