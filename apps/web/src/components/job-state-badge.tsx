import { Badge } from "@relay/ui/components/badge";
import { cn } from "@relay/ui/lib/utils";

import type { JobState } from "@/lib/api-types.gen";
import { STATE_LABEL } from "@/lib/format";

const TONE: Record<JobState, string> = {
  awaiting_approval: "bg-primary text-primary-foreground",
  needs_decision: "bg-accent text-accent-foreground ring-1 ring-primary/40",
  awaiting_project: "bg-accent text-accent-foreground",
  stalled: "bg-destructive/10 text-destructive dark:bg-destructive/20",
  pending: "bg-secondary text-secondary-foreground",
  claimed: "bg-secondary text-secondary-foreground",
  done: "border-primary/40 bg-transparent text-primary",
  discarded: "border-border bg-transparent text-muted-foreground",
  skipped: "border-border bg-transparent text-muted-foreground",
};

export function JobStateBadge({ state, className }: { state: JobState; className?: string }) {
  return (
    <Badge variant="outline" className={cn("h-6 rounded-full px-2.5", TONE[state], className)}>
      {STATE_LABEL[state]}
    </Badge>
  );
}
