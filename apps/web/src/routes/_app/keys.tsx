import { Alert, AlertDescription, AlertTitle } from "@relay/ui/components/alert";
import { Badge } from "@relay/ui/components/badge";
import { Button } from "@relay/ui/components/button";
import { Checkbox } from "@relay/ui/components/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@relay/ui/components/dialog";
import { Input } from "@relay/ui/components/input";
import { useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { KeyRound, Plus, TriangleAlert } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { CopyButton } from "@/components/copy-button";
import { Field } from "@/components/field";
import { Page } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { buttonClass, dialogClass, fieldClass } from "@/components/ui-classes";
import { api } from "@/lib/api";
import type {
  CreateKeyRequest,
  CreateKeyResponse,
  KeyView,
  OKResponse,
  Scope,
} from "@/lib/api-types.gen";
import { ScopeJobsRead, ScopeJobsWork } from "@/lib/api-types.gen";
import { formatDateTime, timeAgo } from "@/lib/format";
import { useApiMutation } from "@/lib/mutations";
import { keysQuery } from "@/lib/queries";

export const Route = createFileRoute("/_app/keys")({
  component: KeysPage,
});

const SCOPES: { value: Scope; label: string; hint: string }[] = [
  {
    value: ScopeJobsWork,
    label: "Work jobs",
    hint: "Claim jobs, report progress, ask for decisions, submit results, skip.",
  },
  {
    value: ScopeJobsRead,
    label: "Read jobs",
    hint: "Read a job and fetch its attachments. Nothing else.",
  },
];

function keyStatus(key: KeyView): "revoked" | "expired" | "active" {
  if (key.revoked_at) return "revoked";
  if (new Date(key.expires_at).getTime() <= Date.now()) return "expired";
  return "active";
}

function KeysPage() {
  const { data, error, isPending, refetch } = useQuery(keysQuery);
  const [creating, setCreating] = useState(false);
  const [revoking, setRevoking] = useState<KeyView | null>(null);

  const revoke = useApiMutation<OKResponse, number>({
    mutationFn: (id) => api<OKResponse>("POST", `/api/keys/${id}/revoke`),
    invalidate: [keysQuery.queryKey],
    success: "Key revoked",
    onSuccess: () => setRevoking(null),
  });

  return (
    <Page
      title="API keys"
      description="Keys agents use to reach Relay over MCP."
      actions={
        <Button className={buttonClass} onClick={() => setCreating(true)}>
          <Plus data-icon="inline-start" />
          New key
        </Button>
      }
    >
      {isPending ? (
        <ListSkeleton rows={3} />
      ) : error && !data ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : data.keys.length === 0 ? (
        <EmptyState
          icon={KeyRound}
          title="No API keys"
          description="Create a key to let an agent claim jobs."
          action={
            <Button className={buttonClass} onClick={() => setCreating(true)}>
              <Plus data-icon="inline-start" />
              New key
            </Button>
          }
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {data.keys.map((key) => (
            <KeyCard key={key.id} apiKey={key} onRevoke={() => setRevoking(key)} />
          ))}
        </ul>
      )}

      <CreateKeyDialog open={creating} onOpenChange={setCreating} />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={`Revoke ${revoking?.name ?? "key"}?`}
        description="Any agent using this key stops working immediately. This cannot be undone."
        confirmLabel="Revoke key"
        destructive
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate(revoking.id)}
      />
    </Page>
  );
}

function KeyCard({ apiKey: key, onRevoke }: { apiKey: KeyView; onRevoke: () => void }) {
  const status = keyStatus(key);
  return (
    <li className="bg-card flex flex-col gap-3 rounded-2xl border p-4">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="font-medium [overflow-wrap:anywhere]">{key.name}</h2>
        <Badge
          variant="outline"
          className={
            status === "active"
              ? "border-primary/40 text-primary h-6 rounded-full px-2.5"
              : "text-destructive h-6 rounded-full border-destructive/30 px-2.5"
          }
        >
          {status === "active" ? "Active" : status === "revoked" ? "Revoked" : "Expired"}
        </Badge>
        <code className="text-muted-foreground ml-auto font-mono text-[length:var(--text-meta)]">
          {key.prefix}…
        </code>
      </div>

      <ul className="flex flex-wrap gap-1.5" aria-label="Scopes">
        {key.scopes.map((s) => (
          <li key={s}>
            <Badge variant="secondary" className="h-6 rounded-full px-2.5 font-mono">
              {s}
            </Badge>
          </li>
        ))}
      </ul>

      <dl className="text-muted-foreground grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[length:var(--text-meta)]">
        <dt>Expires</dt>
        <dd>{formatDateTime(key.expires_at)}</dd>
        <dt>Last used</dt>
        <dd>
          {key.last_used_at ? (
            <>
              {timeAgo(key.last_used_at)} ago
              {key.last_used_ip && <span className="font-mono"> from {key.last_used_ip}</span>}
            </>
          ) : (
            "Never"
          )}
        </dd>
        {key.known_ips.length > 0 && (
          <>
            <dt>Known IPs</dt>
            <dd className="font-mono [overflow-wrap:anywhere]">{key.known_ips.join(", ")}</dd>
          </>
        )}
        {key.revoked_at && (
          <>
            <dt>Revoked</dt>
            <dd>{formatDateTime(key.revoked_at)}</dd>
          </>
        )}
      </dl>

      {!key.revoked_at && (
        <Button
          variant="destructive"
          className={`${buttonClass} self-start`}
          onClick={onRevoke}
          aria-label={`Revoke ${key.name}`}
        >
          Revoke
        </Button>
      )}
    </li>
  );
}

function CreateKeyDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [name, setName] = useState("");
  const [scopes, setScopes] = useState<Scope[]>([ScopeJobsWork, ScopeJobsRead]);
  const [days, setDays] = useState("90");
  const [created, setCreated] = useState<CreateKeyResponse | null>(null);

  const create = useApiMutation<CreateKeyResponse, CreateKeyRequest>({
    mutationFn: (body) => api<CreateKeyResponse>("POST", "/api/keys", body),
    invalidate: [keysQuery.queryKey],
    onSuccess: setCreated,
  });

  const daysNum = Number(days);
  const valid =
    name.trim() !== "" && scopes.length > 0 && Number.isInteger(daysNum) && daysNum >= 1;

  function close(next: boolean) {
    onOpenChange(next);
    if (!next) {
      // Wipe the secret and the form the moment the dialog closes.
      setCreated(null);
      setName("");
      setScopes([ScopeJobsWork, ScopeJobsRead]);
      setDays("90");
    }
  }

  function toggle(scope: Scope, on: boolean) {
    setScopes((prev) => (on ? [...prev, scope] : prev.filter((s) => s !== scope)));
  }

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className={dialogClass} showCloseButton={!created}>
        {created ? (
          <>
            <DialogHeader>
              <DialogTitle className="text-base font-semibold">Copy your new key</DialogTitle>
              <DialogDescription className="text-sm">Name: {created.info.name}</DialogDescription>
            </DialogHeader>
            <Alert>
              <TriangleAlert />
              <AlertTitle className="text-sm font-medium">
                This is the only time you will see it
              </AlertTitle>
              <AlertDescription className="text-sm">
                Relay stores only a hash. If you lose the key, revoke it and make a new one.
              </AlertDescription>
            </Alert>
            <code
              className="bg-muted block rounded-xl p-3 font-mono text-[13px] break-all select-all"
              aria-label="API key"
            >
              {created.key}
            </code>
            <DialogFooter>
              <CopyButton value={created.key} label="Copy key" />
              <Button className={buttonClass} onClick={() => close(false)}>
                I have saved it
              </Button>
            </DialogFooter>
          </>
        ) : (
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (valid) create.mutate({ name: name.trim(), scopes, expires_in_days: daysNum });
            }}
          >
            <DialogHeader>
              <DialogTitle className="text-base font-semibold">New API key</DialogTitle>
              <DialogDescription className="text-sm">
                One key per agent keeps revoking simple.
              </DialogDescription>
            </DialogHeader>
            <Field label="Name">
              <Input
                value={name}
                onChange={(e) => setName(e.target.value)}
                className={fieldClass}
                placeholder="orca-laptop"
                autoComplete="off"
                maxLength={64}
              />
            </Field>
            <fieldset className="grid gap-2">
              <legend className="mb-1 text-sm font-medium">Scopes</legend>
              {SCOPES.map(({ value, label, hint }) => (
                <label key={value} className="flex items-start gap-3 py-1">
                  <Checkbox
                    className="mt-0.5"
                    checked={scopes.includes(value)}
                    onCheckedChange={(on) => toggle(value, on)}
                  />
                  <span className="grid gap-0.5">
                    <span className="text-sm font-medium">
                      {label}{" "}
                      <code className="text-muted-foreground font-mono text-xs">{value}</code>
                    </span>
                    <span className="text-muted-foreground text-[length:var(--text-meta)]">
                      {hint}
                    </span>
                  </span>
                </label>
              ))}
            </fieldset>
            <Field label="Expires in (days)" hint="The key stops working after this many days.">
              <Input
                type="number"
                inputMode="numeric"
                min={1}
                value={days}
                onChange={(e) => setDays(e.target.value)}
                className={fieldClass}
              />
            </Field>
            <DialogFooter>
              <Button type="submit" className={buttonClass} disabled={!valid || create.isPending}>
                Create key
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
