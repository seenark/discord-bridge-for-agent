import { Button } from "@relay/ui/components/button";
import { Tabs, TabsList, TabsTrigger } from "@relay/ui/components/tabs";
import { useInfiniteQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { History } from "lucide-react";
import { useState } from "react";

import { JobRow } from "@/components/job-row";
import { Page } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { buttonClass } from "@/components/ui-classes";
import type { JobState } from "@/lib/api-types.gen";
import { historyQuery } from "@/lib/queries";

export const Route = createFileRoute("/_app/history")({
  component: HistoryPage,
});

const FILTERS = {
  all: { label: "All", states: [] as JobState[] },
  open: {
    label: "Open",
    states: [
      "awaiting_project",
      "pending",
      "claimed",
      "needs_decision",
      "awaiting_approval",
      "stalled",
    ] as JobState[],
  },
  done: { label: "Done", states: ["done"] as JobState[] },
  skipped: { label: "Skipped", states: ["skipped"] as JobState[] },
  discarded: { label: "Discarded", states: ["discarded"] as JobState[] },
};
type FilterKey = keyof typeof FILTERS;

function HistoryPage() {
  const [filter, setFilter] = useState<FilterKey>("all");
  const { data, error, isPending, refetch, hasNextPage, fetchNextPage, isFetchingNextPage } =
    useInfiniteQuery(historyQuery(FILTERS[filter].states));
  const jobs = data?.pages.flatMap((p) => p.jobs) ?? [];

  return (
    <Page title="History" description="Every job Relay has handled, who asked and what happened.">
      <Tabs value={filter} onValueChange={(v) => setFilter(v as FilterKey)}>
        <div className="-mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
          <TabsList variant="line" aria-label="Filter by state">
            {Object.entries(FILTERS).map(([key, { label }]) => (
              <TabsTrigger key={key} value={key} className="h-9 px-3 text-sm">
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
      </Tabs>

      {isPending ? (
        <ListSkeleton rows={5} />
      ) : error && !data ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : jobs.length === 0 ? (
        <EmptyState
          icon={History}
          title="No jobs here"
          description="Jobs that match this filter will appear here."
        />
      ) : (
        <>
          <ul className="flex flex-col gap-3">
            {jobs.map((job) => (
              <JobRow key={job.id} job={job} />
            ))}
          </ul>
          {hasNextPage && (
            <Button
              variant="outline"
              className={buttonClass}
              disabled={isFetchingNextPage}
              onClick={() => fetchNextPage()}
            >
              {isFetchingNextPage ? "Loading…" : "Load older jobs"}
            </Button>
          )}
        </>
      )}
    </Page>
  );
}
