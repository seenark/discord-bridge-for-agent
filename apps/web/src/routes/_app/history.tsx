import { createFileRoute } from "@tanstack/react-router";
import { History } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState } from "@/components/states";

export const Route = createFileRoute("/_app/history")({
  component: HistoryPage,
});

function HistoryPage() {
  return (
    <Page title="History" description="Every job Relay has handled.">
      <EmptyState
        icon={History}
        title="No history yet"
        description="Finished jobs will appear here."
      />
    </Page>
  );
}
