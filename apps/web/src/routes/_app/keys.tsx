import { createFileRoute } from "@tanstack/react-router";
import { KeyRound } from "lucide-react";

import { Page } from "@/components/page";
import { EmptyState } from "@/components/states";

export const Route = createFileRoute("/_app/keys")({
  component: KeysPage,
});

function KeysPage() {
  return (
    <Page title="API keys" description="Keys agents use to reach Relay over MCP.">
      <EmptyState
        icon={KeyRound}
        title="No API keys"
        description="Create a key to let an agent claim jobs."
      />
    </Page>
  );
}
