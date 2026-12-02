import { Badge } from "@relay/ui/components/badge";
import { GitBranch, GitCommit, GitPullRequest, Link2 } from "lucide-react";
import type { ComponentType } from "react";

import type { Artifact, ArtifactKind, ResultView } from "@/lib/api-types.gen";
import { humanize } from "@/lib/format";

const ARTIFACT_ICON: Record<ArtifactKind, ComponentType<{ className?: string }>> = {
  branch: GitBranch,
  pr: GitPullRequest,
  commit: GitCommit,
  link: Link2,
};

export function ArtifactChip({ artifact }: { artifact: Artifact }) {
  const Icon = ARTIFACT_ICON[artifact.kind] ?? Link2;
  const body = (
    <>
      <Icon className="size-3.5 shrink-0" />
      <span className="truncate">{artifact.label || artifact.url || humanize(artifact.kind)}</span>
    </>
  );
  const cls =
    "bg-secondary text-secondary-foreground inline-flex h-8 max-w-full items-center gap-1.5 rounded-full px-3 text-[length:var(--text-meta)]";
  return artifact.url ? (
    <a
      href={artifact.url}
      target="_blank"
      rel="noopener noreferrer nofollow"
      className={`${cls} hover:bg-accent hover:text-accent-foreground transition-colors`}
    >
      {body}
    </a>
  ) : (
    <span className={cls}>{body}</span>
  );
}

/** What the agent concluded: category, confidence, summary, artifacts. */
export function ResultPanel({ result }: { result: ResultView }) {
  const pct = Math.round(result.confidence * 100);
  return (
    <section
      aria-labelledby="result-heading"
      className="bg-card flex flex-col gap-3 rounded-2xl border p-4"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h2 id="result-heading" className="text-sm font-semibold">
          Agent result
        </h2>
        <Badge variant="secondary" className="h-6 rounded-full px-2.5">
          {humanize(result.category)}
        </Badge>
        <div
          role="meter"
          aria-label="Confidence"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={pct}
          className="text-muted-foreground ml-auto flex items-center gap-2 text-[length:var(--text-meta)]"
        >
          <span className="bg-muted relative h-1.5 w-16 overflow-hidden rounded-full">
            <span className="bg-primary absolute inset-y-0 left-0" style={{ width: `${pct}%` }} />
          </span>
          <span className="tabular-nums">{pct}% confident</span>
        </div>
      </div>
      <p className="text-sm whitespace-pre-wrap [overflow-wrap:anywhere]">{result.summary}</p>
      {result.artifacts.length > 0 && (
        <ul className="flex flex-wrap gap-2" aria-label="Artifacts">
          {result.artifacts.map((a, i) => (
            <li key={`${a.kind}-${a.url ?? a.label}-${i}`} className="max-w-full">
              <ArtifactChip artifact={a} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
