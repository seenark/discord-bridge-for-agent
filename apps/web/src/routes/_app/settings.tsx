import { createFileRoute } from "@tanstack/react-router";
import { Settings } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState } from "@/components/states";

export const Route = createFileRoute("/_app/settings")({
  component: SettingsPage,
});

function SettingsPage() {
  return (
    <Page title="Settings" description="Mappings, timings, categories, retention.">
      <EmptyState
        icon={Settings}
        title="Settings load here"
        description="Project mappings and agent playbooks live on this page."
      />
    </Page>
  );
}
