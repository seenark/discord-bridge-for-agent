import { Alert, AlertDescription, AlertTitle } from "@relay/ui/components/alert";
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, createFileRoute, redirect } from "@tanstack/react-router";
import { PauseCircle } from "lucide-react";

import { AppShell } from "@/components/app-shell";
import { ApiError } from "@/lib/api";
import { meQueryOptions } from "@/lib/auth";
import { statusQuery } from "@/lib/queries";

export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context }) => {
    try {
      await context.queryClient.ensureQueryData(meQueryOptions);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) throw redirect({ to: "/login" });
      throw e;
    }
  },
  component: AppLayout,
});

function AppLayout() {
  const { data: status } = useQuery(statusQuery);
  const pendingCount = status
    ? status.awaiting_approval + status.needs_decision + status.stalled + status.awaiting_project
    : undefined;

  return (
    <AppShell pendingCount={pendingCount}>
      {status?.paused && (
        <div className="mx-auto w-full max-w-3xl px-4 pt-4 md:px-8 md:pt-6">
          <Alert>
            <PauseCircle />
            <AlertTitle className="text-sm font-medium">Relay is paused</AlertTitle>
            <AlertDescription className="text-sm">
              New mentions are ignored until you resume in{" "}
              <Link to="/settings" className="text-primary underline underline-offset-2">
                Settings
              </Link>
              .
            </AlertDescription>
          </Alert>
        </div>
      )}
      <Outlet />
    </AppShell>
  );
}
