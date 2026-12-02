import { Button, buttonVariants } from "@relay/ui/components/button";
import { cn } from "@relay/ui/lib/utils";
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "sonner";

import { Wordmark } from "@/components/logo";
import { ApiError, api, resetCsrfToken } from "@/lib/api";
import { meQueryOptions } from "@/lib/auth";

export const Route = createFileRoute("/login")({
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.fetchQuery(meQueryOptions).catch(() => null);
    if (me) throw redirect({ to: "/" });
  },
  component: LoginPage,
});

function LoginPage() {
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);

  async function devLogin() {
    setBusy(true);
    try {
      await api("POST", "/api/auth/dev-login", undefined, { csrf: false, redirectOn401: false });
      resetCsrfToken();
      await navigate({ to: "/", reloadDocument: true });
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : "Dev login failed");
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-svh w-full max-w-sm flex-col justify-center gap-10 px-6 py-12">
      <div className="flex flex-col gap-4">
        <Wordmark className="[&_img]:size-12 [&_span]:text-2xl" />
        <h1 className="text-[length:var(--text-display)] leading-tight font-semibold">
          Approve what your agent says before it says it.
        </h1>
        <p className="text-muted-foreground">
          Relay turns Discord mentions into jobs and holds every drafted reply until you sign it
          off.
        </p>
      </div>
      <div className="flex flex-col gap-3">
        <a
          href="/api/auth/login"
          className={cn(buttonVariants({ size: "lg" }), "h-12 w-full justify-center text-base")}
        >
          Continue with Discord
        </a>
        {import.meta.env.DEV && (
          <Button
            variant="outline"
            size="lg"
            className="h-12 w-full"
            disabled={busy}
            onClick={devLogin}
          >
            Dev login
          </Button>
        )}
        <p className="text-muted-foreground text-center text-xs">
          Only the server owner can sign in.
        </p>
      </div>
    </main>
  );
}
