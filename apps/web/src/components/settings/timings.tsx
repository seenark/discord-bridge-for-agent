import { Button } from "@relay/ui/components/button";
import { Input } from "@relay/ui/components/input";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { Field } from "@/components/field";
import { ErrorState, ListSkeleton } from "@/components/states";
import { buttonClass, fieldClass } from "@/components/ui-classes";
import { api } from "@/lib/api";
import type { Settings, SettingsResponse, UpdateSettingsRequest } from "@/lib/api-types.gen";
import { useApiMutation } from "@/lib/mutations";
import { settingsQuery, statusQuery } from "@/lib/queries";

type NumericKey = Exclude<keyof Settings, "paused">;

interface TimingField {
  key: NumericKey;
  label: string;
  hint: string;
  unit: string;
  /** Wire seconds (or raw count) per displayed unit. */
  factor: number;
  min: number;
  max?: number;
}

const FIELDS: TimingField[] = [
  {
    key: "debounce_seconds",
    label: "Debounce",
    hint: "How long Relay waits after a mention for the mentioner to finish.",
    unit: "seconds",
    factor: 1,
    min: 1,
  },
  {
    key: "typing_extension_seconds",
    label: "Typing extension",
    hint: "Each time the mentioner types, the wait is pushed to this long from now.",
    unit: "seconds",
    factor: 1,
    min: 1,
  },
  {
    key: "debounce_hard_cap_seconds",
    label: "Hard cap",
    hint: "The wait never goes beyond this, however much they type.",
    unit: "seconds",
    factor: 1,
    min: 1,
  },
  {
    key: "follow_up_window_seconds",
    label: "Follow-up window",
    hint: "Later messages from the mentioner join the same job for this long.",
    unit: "minutes",
    factor: 60,
    min: 0,
  },
  {
    key: "lease_seconds",
    label: "Lease",
    hint: "How long an agent's claim holds before the job is retried.",
    unit: "minutes",
    factor: 60,
    min: 1,
  },
  {
    key: "timeline_size",
    label: "Timeline size",
    hint: "Messages of channel context collected into a job.",
    unit: "messages",
    factor: 1,
    min: 1,
    max: 100,
  },
  {
    key: "retention_days",
    label: "Retention",
    hint: "Timelines and images are deleted after this long. Who asked, category and summary stay.",
    unit: "days",
    factor: 1,
    min: 1,
  },
];

const toDisplay = (f: TimingField, s: Settings) => String(+(s[f.key] / f.factor).toFixed(2));

export function TimingsSection() {
  const { data, error, isPending, refetch } = useQuery(settingsQuery);
  if (isPending) return <ListSkeleton rows={3} />;
  if (!data) return <ErrorState error={error} onRetry={() => refetch()} />;
  // Remount on server change so the form never shows stale values.
  return <TimingsForm key={JSON.stringify(data)} settings={data} />;
}

function TimingsForm({ settings }: { settings: Settings }) {
  const queryClient = useQueryClient();
  const [draft, setDraft] = useState<Record<NumericKey, string>>(
    () =>
      Object.fromEntries(FIELDS.map((f) => [f.key, toDisplay(f, settings)])) as Record<
        NumericKey,
        string
      >,
  );

  const save = useApiMutation<SettingsResponse, UpdateSettingsRequest>({
    mutationFn: (body) => api<SettingsResponse>("PUT", "/api/settings", body),
    invalidate: [statusQuery.queryKey],
    success: "Timings saved",
    onSuccess: (s) => queryClient.setQueryData(settingsQuery.queryKey, s),
  });

  const invalid = (f: TimingField) => {
    const n = Number(draft[f.key]);
    return (
      !Number.isFinite(n) ||
      draft[f.key].trim() === "" ||
      n < f.min ||
      (f.max !== undefined && n > f.max)
    );
  };
  const dirty = FIELDS.some((f) => draft[f.key] !== toDisplay(f, settings));
  const hasErrors = FIELDS.some(invalid);

  function submit(e: React.FormEvent) {
    e.preventDefault();
    const body: UpdateSettingsRequest = { ...settings };
    for (const f of FIELDS) body[f.key] = Math.round(Number(draft[f.key]) * f.factor);
    save.mutate(body);
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <div className="grid gap-5 sm:grid-cols-2">
        {FIELDS.map((f) => (
          <Field key={f.key} label={`${f.label} (${f.unit})`} hint={f.hint}>
            <Input
              type="number"
              inputMode="decimal"
              min={f.min}
              max={f.max}
              step="any"
              value={draft[f.key]}
              onChange={(e) => setDraft((d) => ({ ...d, [f.key]: e.target.value }))}
              className={fieldClass}
              aria-invalid={invalid(f) || undefined}
            />
          </Field>
        ))}
      </div>
      <div className="flex gap-2">
        <Button
          type="submit"
          className={buttonClass}
          disabled={!dirty || hasErrors || save.isPending}
        >
          Save timings
        </Button>
        <Button
          type="button"
          variant="ghost"
          className={buttonClass}
          disabled={!dirty}
          onClick={() =>
            setDraft(
              Object.fromEntries(FIELDS.map((f) => [f.key, toDisplay(f, settings)])) as Record<
                NumericKey,
                string
              >,
            )
          }
        >
          Reset
        </Button>
      </div>
    </form>
  );
}
