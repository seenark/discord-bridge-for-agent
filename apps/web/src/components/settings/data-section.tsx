import { Alert, AlertDescription, AlertTitle } from "@relay/ui/components/alert";
import { Button } from "@relay/ui/components/button";
import { Download, TriangleAlert, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/confirm-dialog";
import { buttonClass } from "@/components/ui-classes";
import { api } from "@/lib/api";
import type { ExportDocument, ImportResponse } from "@/lib/api-types.gen";
import { pluralize } from "@/lib/format";
import { errorMessage, useApiMutation } from "@/lib/mutations";
import { categoriesQuery, mappingsQuery, settingsQuery, statusQuery } from "@/lib/queries";

function isExportDocument(value: unknown): value is ExportDocument {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.version === "number" &&
    typeof v.settings === "object" &&
    Array.isArray(v.mappings) &&
    Array.isArray(v.categories)
  );
}

export function DataSection() {
  const fileInput = useRef<HTMLInputElement>(null);
  const [pending, setPending] = useState<{ doc: ExportDocument; name: string } | null>(null);
  const [exporting, setExporting] = useState(false);

  async function download() {
    setExporting(true);
    try {
      const doc = await api<ExportDocument>("GET", "/api/export");
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `relay-config-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setExporting(false);
    }
  }

  async function pickFile(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    try {
      const doc: unknown = JSON.parse(await file.text());
      if (!isExportDocument(doc)) throw new Error("not a Relay export");
      setPending({ doc, name: file.name });
    } catch {
      toast.error("That file is not a Relay export.");
    }
  }

  const upload = useApiMutation<ImportResponse, ExportDocument>({
    mutationFn: (doc) => api<ImportResponse>("POST", "/api/import", doc),
    invalidate: [
      settingsQuery.queryKey,
      mappingsQuery.queryKey,
      categoriesQuery.queryKey,
      statusQuery.queryKey,
    ],
    success: (r) =>
      `Imported ${pluralize(r.mappings, "mapping")} and ${pluralize(r.categories, "category", "categories")}`,
    onSuccess: () => setPending(null),
  });

  return (
    <div className="flex flex-col gap-4">
      <p className="text-muted-foreground text-sm">
        Back up or move settings, channel mappings and categories as a JSON file. API keys and jobs
        are not included.
      </p>
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button className={buttonClass} onClick={download} disabled={exporting}>
          <Download data-icon="inline-start" />
          Export JSON
        </Button>
        <Button
          variant="outline"
          className={buttonClass}
          onClick={() => fileInput.current?.click()}
        >
          <Upload data-icon="inline-start" />
          Import JSON
        </Button>
        <input
          ref={fileInput}
          type="file"
          accept="application/json,.json"
          className="sr-only"
          tabIndex={-1}
          aria-label="Import file"
          onChange={pickFile}
        />
      </div>

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => !open && setPending(null)}
        title="Replace your configuration?"
        description={
          pending && (
            <span className="grid gap-3">
              <span>
                {pending.name} holds {pluralize(pending.doc.mappings.length, "mapping")} and{" "}
                {pluralize(pending.doc.categories.length, "category", "categories")}, plus settings.
              </span>
              <Alert>
                <TriangleAlert />
                <AlertTitle className="text-sm font-medium">
                  This overwrites what you have now
                </AlertTitle>
                <AlertDescription className="text-sm">
                  Export first if you may want the current setup back.
                </AlertDescription>
              </Alert>
            </span>
          )
        }
        confirmLabel="Import"
        pending={upload.isPending}
        onConfirm={() => pending && upload.mutate(pending.doc)}
      />
    </div>
  );
}
