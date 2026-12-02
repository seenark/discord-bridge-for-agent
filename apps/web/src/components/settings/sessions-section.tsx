import { Button } from "@relay/ui/components/button";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { LogOut } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { buttonClass } from "@/components/ui-classes";
import { api, resetCsrfToken } from "@/lib/api";
import type { OKResponse } from "@/lib/api-types.gen";
import { useApiMutation } from "@/lib/mutations";

export function SessionsSection() {
  const [confirm, setConfirm] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();

  function leave() {
    resetCsrfToken();
    queryClient.clear();
    void navigate({ to: "/login", reloadDocument: true });
  }

  const logout = useApiMutation<OKResponse>({
    mutationFn: () => api<OKResponse>("POST", "/api/auth/logout"),
    onSuccess: leave,
  });
  const logoutAll = useApiMutation<OKResponse>({
    mutationFn: () => api<OKResponse>("POST", "/api/auth/logout-all"),
    onSuccess: leave,
  });

  return (
    <div className="flex flex-col gap-4">
      <p className="text-muted-foreground text-sm">
        Sessions last 30 days and renew while you use them. Lost a phone? End every session and sign
        in again.
      </p>
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button
          variant="outline"
          className={buttonClass}
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
        >
          <LogOut data-icon="inline-start" />
          Log out here
        </Button>
        <Button variant="destructive" className={buttonClass} onClick={() => setConfirm(true)}>
          Log out everywhere
        </Button>
      </div>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title="Log out of every device?"
        description="Every session, including this one, ends. You will sign in with Discord again."
        confirmLabel="Log out everywhere"
        destructive
        pending={logoutAll.isPending}
        onConfirm={() => logoutAll.mutate()}
      />
    </div>
  );
}
