import { createFileRoute } from "@tanstack/react-router";
import { ScrollText } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState } from "@/components/states";

export const Route = createFileRoute("/_app/audit")({
  component: AuditPage,
});

function AuditPage() {
  return (
    <Page title="Audit log" description="Who did what, and when.">
      <EmptyState
        icon={ScrollText}
        title="No entries yet"
        description="Owner and agent actions are recorded here."
      />
    </Page>
  );
}
