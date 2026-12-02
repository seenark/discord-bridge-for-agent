import { Button } from "@relay/ui/components/button";
import { Link, createFileRoute } from "@tanstack/react-router";
import { ArrowLeft, MessageSquareText } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState } from "@/components/states";

export const Route = createFileRoute("/_app/jobs/$jobId")({
  component: JobDetailPage,
});

function JobDetailPage() {
  const { jobId } = Route.useParams();
  return (
    <Page
      title="Job"
      description={`#${jobId}`}
      actions={
        <Button variant="ghost" render={<Link to="/" />}>
          <ArrowLeft data-icon="inline-start" />
          Pending
        </Button>
      }
    >
      <EmptyState
        icon={MessageSquareText}
        title="Job details"
        description="The conversation, the agent's draft and the approve controls appear here."
      />
    </Page>
  );
}
