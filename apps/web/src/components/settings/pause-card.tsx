import { Switch } from "@relay/ui/components/switch";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "@/lib/api";
import type { SettingsResponse, UpdateSettingsRequest } from "@/lib/api-types.gen";
import { useApiMutation } from "@/lib/mutations";
import { settingsQuery, statusQuery } from "@/lib/queries";

export function PauseCard() {
  const { data: settings } = useQuery(settingsQuery);
  const queryClient = useQueryClient();
  const save = useApiMutation<SettingsResponse, UpdateSettingsRequest>({
    mutationFn: (body) => api<SettingsResponse>("PUT", "/api/settings", body),
    invalidate: [settingsQuery.queryKey, statusQuery.queryKey],
    success: (s) => (s.paused ? "Relay paused" : "Relay resumed"),
    onSuccess: (s) => queryClient.setQueryData(settingsQuery.queryKey, s),
  });

  return (
    <section className="bg-card flex items-center gap-4 rounded-2xl border p-4">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <h2 id="pause-label" className="text-sm font-semibold">
          Pause Relay
        </h2>
        <p id="pause-hint" className="text-muted-foreground text-[length:var(--text-meta)]">
          New mentions are ignored and noted in the audit log. Jobs already queued carry on.
        </p>
      </div>
      <Switch
        aria-labelledby="pause-label"
        aria-describedby="pause-hint"
        checked={settings?.paused ?? false}
        disabled={!settings || save.isPending}
        onCheckedChange={(paused) => settings && save.mutate({ ...settings, paused })}
      />
    </section>
  );
}
