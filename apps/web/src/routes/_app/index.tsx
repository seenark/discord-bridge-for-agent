import { useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { Inbox } from "lucide-react";

import { JobRow } from "@/components/job-row";
import { Page } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { pendingJobsQuery } from "@/lib/queries";

export const Route = createFileRoute("/_app/")({
  component: PendingPage,
});

function PendingPage() {
  const { data, error, isPending, refetch } = useQuery(pendingJobsQuery);

  return (
    <Page title="Pending" description="Everything that is waiting on you, newest first.">
      {isPending ? (
        <ListSkeleton rows={4} />
      ) : error && !data ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : data.jobs.length === 0 ? (
        <EmptyState
          icon={Inbox}
          title="Nothing waiting"
          description="New drafts, questions and stalled jobs show up here."
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {data.jobs.map((job) => (
            <JobRow key={job.id} job={job} />
          ))}
        </ul>
      )}
    </Page>
  );
}
