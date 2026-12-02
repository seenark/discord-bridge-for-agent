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
import { Textarea } from "@relay/ui/components/textarea";
import { useQuery } from "@tanstack/react-query";
import { Pencil, Plus, Tags, Trash2 } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { Field } from "@/components/field";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { areaClass, buttonClass, fieldClass } from "@/components/ui-classes";
import { api } from "@/lib/api";
import type { Category, CategoryRequest, OKResponse } from "@/lib/api-types.gen";
import { humanize } from "@/lib/format";
import { useApiMutation } from "@/lib/mutations";
import { categoriesQuery } from "@/lib/queries";

const NAME_RE = /^[a-z][a-z0-9_]*$/;

export function CategoriesSection() {
  const { data, error, isPending, refetch } = useQuery(categoriesQuery);
  const [editing, setEditing] = useState<Category | "new" | null>(null);
  const [deleting, setDeleting] = useState<Category | null>(null);

  const remove = useApiMutation<OKResponse, string>({
    mutationFn: (name) => api<OKResponse>("DELETE", `/api/categories/${encodeURIComponent(name)}`),
    invalidate: [categoriesQuery.queryKey],
    success: "Category deleted",
    onSuccess: () => setDeleting(null),
  });

  const sorted = data ? [...data.categories].sort((a, b) => a.sort_order - b.sort_order) : [];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-4">
        <p className="text-muted-foreground text-sm">
          The agent picks a category for each job and follows its playbook. Relay prepends its own
          safety rules to every playbook.
        </p>
        <Button className={`${buttonClass} shrink-0`} onClick={() => setEditing("new")}>
          <Plus data-icon="inline-start" />
          Add
        </Button>
      </div>

      {isPending ? (
        <ListSkeleton rows={3} />
      ) : error && !data ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : sorted.length === 0 ? (
        <EmptyState
          icon={Tags}
          title="No categories"
          description="Without categories the agent has no playbooks to follow."
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {sorted.map((c) => (
            <li key={c.name} className="bg-card flex items-start gap-3 rounded-2xl border p-4">
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <p className="font-medium">
                  {humanize(c.name)}{" "}
                  <code className="text-muted-foreground font-mono text-xs">{c.name}</code>
                </p>
                <p className="text-muted-foreground text-[length:var(--text-meta)] [overflow-wrap:anywhere]">
                  {c.description}
                </p>
                <p className="text-muted-foreground line-clamp-2 font-mono text-xs [overflow-wrap:anywhere]">
                  {c.playbook}
                </p>
              </div>
              <Button
                variant="ghost"
                size="icon-lg"
                aria-label={`Edit ${c.name}`}
                onClick={() => setEditing(c)}
              >
                <Pencil />
              </Button>
              <Button
                variant="ghost"
                size="icon-lg"
                className="text-destructive hover:text-destructive"
                aria-label={`Delete ${c.name}`}
                onClick={() => setDeleting(c)}
              >
                <Trash2 />
              </Button>
            </li>
          ))}
        </ul>
      )}

      <Dialog open={editing !== null} onOpenChange={(open) => !open && setEditing(null)}>
        <DialogContent className="max-h-[92svh] overflow-y-auto rounded-2xl p-5 text-sm sm:max-w-2xl">
          {editing !== null && (
            <CategoryForm
              key={editing === "new" ? "new" : editing.name}
              category={editing === "new" ? null : editing}
              nextOrder={sorted.length ? Math.max(...sorted.map((c) => c.sort_order)) + 1 : 1}
              onDone={() => setEditing(null)}
            />
          )}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete ${deleting?.name ?? "category"}?`}
        description="The agent can no longer pick it. Past jobs keep their category label."
        confirmLabel="Delete category"
        destructive
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.name)}
      />
    </div>
  );
}

function CategoryForm({
  category,
  nextOrder,
  onDone,
}: {
  category: Category | null;
  nextOrder: number;
  onDone: () => void;
}) {
  const [form, setForm] = useState<CategoryRequest>(
    category ?? { name: "", description: "", playbook: "", sort_order: nextOrder },
  );

  const save = useApiMutation<Category, CategoryRequest>({
    mutationFn: (body) =>
      category
        ? api<Category>("PUT", `/api/categories/${encodeURIComponent(category.name)}`, body)
        : api<Category>("POST", "/api/categories", body),
    invalidate: [categoriesQuery.queryKey],
    success: category ? "Category saved" : "Category added",
    onSuccess: onDone,
  });

  const nameBad = form.name !== "" && !NAME_RE.test(form.name);
  const valid =
    NAME_RE.test(form.name) && form.description.trim() !== "" && form.playbook.trim() !== "";

  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) save.mutate(form);
      }}
    >
      <DialogHeader>
        <DialogTitle className="text-base font-semibold">
          {category ? `Edit ${category.name}` : "Add category"}
        </DialogTitle>
        <DialogDescription className="text-sm">
          The description tells the agent when to choose this category.
        </DialogDescription>
      </DialogHeader>
      <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
        <Field
          label="Name"
          hint={
            nameBad
              ? "Lowercase letters, digits and underscores, starting with a letter."
              : category
                ? "Names cannot change."
                : "For example docs_update."
          }
        >
          <Input
            value={form.name}
            onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
            className={`${fieldClass} font-mono`}
            readOnly={category !== null}
            autoCapitalize="off"
            spellCheck={false}
            aria-invalid={nameBad || undefined}
          />
        </Field>
        <Field label="Order">
          <Input
            type="number"
            inputMode="numeric"
            value={form.sort_order}
            onChange={(e) =>
              setForm((f) => ({ ...f, sort_order: Math.round(Number(e.target.value)) }))
            }
            className={fieldClass}
          />
        </Field>
      </div>
      <Field label="Description">
        <Input
          value={form.description}
          onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
          className={fieldClass}
        />
      </Field>
      <Field
        label="Playbook"
        hint="Markdown. The numbered steps the agent follows for this kind of job."
      >
        <Textarea
          value={form.playbook}
          onChange={(e) => setForm((f) => ({ ...f, playbook: e.target.value }))}
          className={`${areaClass} min-h-56 font-mono md:text-[13px]`}
          spellCheck={false}
        />
      </Field>
      <DialogFooter>
        <Button type="submit" className={buttonClass} disabled={!valid || save.isPending}>
          {category ? "Save changes" : "Add category"}
        </Button>
      </DialogFooter>
    </form>
  );
}
