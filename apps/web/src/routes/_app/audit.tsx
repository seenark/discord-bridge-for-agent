import { Badge } from "@relay/ui/components/badge";
import { Button } from "@relay/ui/components/button";
import { useInfiniteQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { ScrollText } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { buttonClass } from "@/components/ui-classes";
import { formatDateTime, humanize } from "@/lib/format";
import { auditQuery } from "@/lib/queries";

export const Route = createFileRoute("/_app/audit")({
  component: AuditPage,
});

function AuditPage() {
  const { data, error, isPending, refetch, hasNextPage, fetchNextPage, isFetchingNextPage } =
    useInfiniteQuery(auditQuery);
  const entries = data?.pages.flatMap((p) => p.entries) ?? [];

  return (
    <Page title="Audit log" description="Who did what, and when. Kept forever.">
      {isPending ? (
        <ListSkeleton rows={6} />
      ) : error && !data ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : entries.length === 0 ? (
        <EmptyState
          icon={ScrollText}
          title="No entries yet"
          description="Owner and agent actions are recorded here."
        />
      ) : (
        <>
          <ol className="divide-y rounded-2xl border">
            {entries.map((entry) => (
              <li key={entry.id} className="flex flex-col gap-1 px-4 py-3">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <Badge variant="secondary" className="h-6 rounded-full px-2.5">
                    {humanize(entry.action)}
                  </Badge>
                  {entry.target && (
                    <span className="text-muted-foreground font-mono text-[length:var(--text-meta)]">
                      {entry.target}
                    </span>
                  )}
                  <time
                    dateTime={entry.at}
                    className="text-muted-foreground ml-auto text-[length:var(--text-meta)] tabular-nums"
                  >
                    {formatDateTime(entry.at)}
                  </time>
                </div>
                {entry.detail && <p className="text-sm [overflow-wrap:anywhere]">{entry.detail}</p>}
                <p className="text-muted-foreground text-[length:var(--text-meta)]">
                  by {entry.actor}
                </p>
              </li>
            ))}
          </ol>
          {hasNextPage && (
            <Button
              variant="outline"
              className={buttonClass}
              disabled={isFetchingNextPage}
              onClick={() => fetchNextPage()}
            >
              {isFetchingNextPage ? "Loading…" : "Load older entries"}
            </Button>
          )}
        </>
      )}
    </Page>
  );
}
