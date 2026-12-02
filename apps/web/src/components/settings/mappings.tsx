import { Button } from "@relay/ui/components/button";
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
import { Link2, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { Field } from "@/components/field";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { buttonClass, dialogClass, fieldClass } from "@/components/ui-classes";
import { api } from "@/lib/api";
import type { ChannelMapping, MappingRequest, OKResponse } from "@/lib/api-types.gen";
import { isRepo } from "@/lib/format";
import { useApiMutation } from "@/lib/mutations";
import { mappingsQuery } from "@/lib/queries";

const EMPTY: MappingRequest = { guild_id: "", channel_id: "", channel_name: "", repo: "" };

export function MappingsSection() {
  const { data, error, isPending, refetch } = useQuery(mappingsQuery);
  const [editing, setEditing] = useState<ChannelMapping | "new" | null>(null);
  const [deleting, setDeleting] = useState<ChannelMapping | null>(null);

  const remove = useApiMutation<OKResponse, number>({
    mutationFn: (id) => api<OKResponse>("DELETE", `/api/mappings/${id}`),
    invalidate: [mappingsQuery.queryKey],
    success: "Mapping deleted",
    onSuccess: () => setDeleting(null),
  });

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-4">
        <p className="text-muted-foreground text-sm">
          Mentions only become jobs in mapped channels. Threads use their parent channel.
        </p>
        <Button className={`${buttonClass} shrink-0`} onClick={() => setEditing("new")}>
          <Plus data-icon="inline-start" />
          Add
        </Button>
      </div>

      {isPending ? (
        <ListSkeleton rows={2} />
      ) : error && !data ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : data.mappings.length === 0 ? (
        <EmptyState
          icon={Link2}
          title="No channel mappings"
          description="Map a channel to a repository so mentions there reach your agent."
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {data.mappings.map((m) => (
            <li key={m.id} className="bg-card flex items-center gap-3 rounded-2xl border p-4">
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <p className="font-medium [overflow-wrap:anywhere]">
                  {m.channel_name || m.channel_id}
                </p>
                <p className="text-muted-foreground font-mono text-[length:var(--text-meta)] [overflow-wrap:anywhere]">
                  {m.repo}
                </p>
                <p className="text-muted-foreground font-mono text-xs [overflow-wrap:anywhere]">
                  {m.guild_id} / {m.channel_id}
                </p>
              </div>
              <Button
                variant="ghost"
                size="icon-lg"
                aria-label={`Edit ${m.channel_name || m.channel_id}`}
                onClick={() => setEditing(m)}
              >
                <Pencil />
              </Button>
              <Button
                variant="ghost"
                size="icon-lg"
                className="text-destructive hover:text-destructive"
                aria-label={`Delete ${m.channel_name || m.channel_id}`}
                onClick={() => setDeleting(m)}
              >
                <Trash2 />
              </Button>
            </li>
          ))}
        </ul>
      )}

      <MappingDialog editing={editing} onClose={() => setEditing(null)} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title="Delete this mapping?"
        description="Mentions in that channel stop becoming jobs. Existing jobs are kept."
        confirmLabel="Delete mapping"
        destructive
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
      />
    </div>
  );
}

function MappingDialog({
  editing,
  onClose,
}: {
  editing: ChannelMapping | "new" | null;
  onClose: () => void;
}) {
  return (
    <Dialog open={editing !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className={dialogClass}>
        {editing !== null && (
          <MappingForm
            // Remount per target so the form starts from the right values.
            key={editing === "new" ? "new" : editing.id}
            mapping={editing === "new" ? null : editing}
            onDone={onClose}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function MappingForm({ mapping, onDone }: { mapping: ChannelMapping | null; onDone: () => void }) {
  const [form, setForm] = useState<MappingRequest>(
    mapping
      ? {
          guild_id: mapping.guild_id,
          channel_id: mapping.channel_id,
          channel_name: mapping.channel_name,
          repo: mapping.repo,
        }
      : EMPTY,
  );
  const set = (key: keyof MappingRequest) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setForm((f) => ({ ...f, [key]: e.target.value }));

  const save = useApiMutation<ChannelMapping, MappingRequest>({
    mutationFn: (body) =>
      mapping
        ? api<ChannelMapping>("PUT", `/api/mappings/${mapping.id}`, body)
        : api<ChannelMapping>("POST", "/api/mappings", body),
    invalidate: [mappingsQuery.queryKey],
    success: mapping ? "Mapping updated" : "Mapping added",
    onSuccess: onDone,
  });

  const repo = form.repo.trim();
  const repoBad = repo !== "" && !isRepo(repo);
  const valid =
    form.guild_id.trim() !== "" && form.channel_id.trim() !== "" && repo !== "" && !repoBad;

  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid)
          save.mutate({
            guild_id: form.guild_id.trim(),
            channel_id: form.channel_id.trim(),
            channel_name: form.channel_name.trim(),
            repo,
          });
      }}
    >
      <DialogHeader>
        <DialogTitle className="text-base font-semibold">
          {mapping ? "Edit mapping" : "Add mapping"}
        </DialogTitle>
        <DialogDescription className="text-sm">
          Copy the IDs from Discord with Developer Mode on.
        </DialogDescription>
      </DialogHeader>
      <Field label="Channel name" hint="Only a label for you.">
        <Input
          value={form.channel_name}
          onChange={set("channel_name")}
          className={fieldClass}
          placeholder="#backend"
        />
      </Field>
      <Field label="Server (guild) ID">
        <Input
          value={form.guild_id}
          onChange={set("guild_id")}
          className={`${fieldClass} font-mono`}
          inputMode="numeric"
        />
      </Field>
      <Field label="Channel ID">
        <Input
          value={form.channel_id}
          onChange={set("channel_id")}
          className={`${fieldClass} font-mono`}
          inputMode="numeric"
        />
      </Field>
      <Field label="Repository" hint={repoBad ? "Use the form owner/repo." : "owner/repo"}>
        <Input
          value={form.repo}
          onChange={set("repo")}
          className={`${fieldClass} font-mono`}
          placeholder="acme/web"
          autoCapitalize="off"
          spellCheck={false}
          aria-invalid={repoBad || undefined}
        />
      </Field>
      <DialogFooter>
        <Button type="submit" className={buttonClass} disabled={!valid || save.isPending}>
          {mapping ? "Save changes" : "Add mapping"}
        </Button>
      </DialogFooter>
    </form>
  );
}
