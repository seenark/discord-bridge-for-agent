import { createFileRoute } from "@tanstack/react-router";
import { Inbox } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState } from "@/components/states";

export const Route = createFileRoute("/_app/")({
  component: PendingPage,
});

function PendingPage() {
  return (
    <Page title="Pending" description="Replies waiting for your approval.">
      <EmptyState
        icon={Inbox}
        title="Nothing waiting"
        description="New drafts and decision requests show up here."
      />
    </Page>
  );
}
