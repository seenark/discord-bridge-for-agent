import { Button, buttonVariants } from "@relay/ui/components/button";
import { cn } from "@relay/ui/lib/utils";
import { Alert, AlertDescription, AlertTitle } from "@relay/ui/components/alert";
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { ShieldAlert } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { z } from "zod";

import { Wordmark } from "@/components/logo";
import { ApiError, api, resetCsrfToken } from "@/lib/api";
import { meQueryOptions } from "@/lib/auth";

const LOGIN_ERRORS: Record<string, { title: string; body: string }> = {
  not_owner: {
    title: "That Discord account is not the owner",
    body: "Relay only lets the owner sign in. Switch to the owner account in Discord and try again.",
  },
};

export const Route = createFileRoute("/login")({
  validateSearch: z.object({ error: z.string().optional().catch(undefined) }),
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.fetchQuery(meQueryOptions).catch(() => null);
    if (me) throw redirect({ to: "/" });
  },
  component: LoginPage,
});

function LoginPage() {
  const navigate = useNavigate();
  const { error } = Route.useSearch();
  const loginError = error
    ? (LOGIN_ERRORS[error] ?? {
        title: "Sign-in failed",
        body: "Discord did not complete the sign-in. Try again.",
      })
    : null;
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
        {loginError && (
          <Alert variant="destructive">
            <ShieldAlert />
            <AlertTitle className="text-sm font-medium">{loginError.title}</AlertTitle>
            <AlertDescription className="text-sm">{loginError.body}</AlertDescription>
          </Alert>
        )}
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
