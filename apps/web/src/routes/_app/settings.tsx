import { Tabs, TabsContent, TabsList, TabsTrigger } from "@relay/ui/components/tabs";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { z } from "zod";

import { Page } from "@/components/page";
import { CategoriesSection } from "@/components/settings/categories";
import { DataSection } from "@/components/settings/data-section";
import { MappingsSection } from "@/components/settings/mappings";
import { PauseCard } from "@/components/settings/pause-card";
import { SessionsSection } from "@/components/settings/sessions-section";
import { TimingsSection } from "@/components/settings/timings";

const TABS = ["general", "channels", "categories", "data", "account"] as const;
type Tab = (typeof TABS)[number];

const LABELS: Record<Tab, string> = {
  general: "General",
  channels: "Channels",
  categories: "Categories",
  data: "Export",
  account: "Sessions",
};

export const Route = createFileRoute("/_app/settings")({
  validateSearch: z.object({ tab: z.enum(TABS).optional().catch(undefined) }),
  component: SettingsPage,
});

function SettingsPage() {
  const { tab = "general" } = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });

  return (
    <Page title="Settings" description="Channels, timings, playbooks and sessions.">
      <Tabs
        value={tab}
        onValueChange={(next) => navigate({ search: { tab: next as Tab }, replace: true })}
        className="gap-5"
      >
        <div className="-mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
          <TabsList variant="line" aria-label="Settings sections">
            {TABS.map((t) => (
              <TabsTrigger key={t} value={t} className="h-9 px-3 text-sm">
                {LABELS[t]}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>

        <TabsContent value="general" className="flex flex-col gap-6">
          <PauseCard />
          <TimingsSection />
        </TabsContent>
        <TabsContent value="channels">
          <MappingsSection />
        </TabsContent>
        <TabsContent value="categories">
          <CategoriesSection />
        </TabsContent>
        <TabsContent value="data">
          <DataSection />
        </TabsContent>
        <TabsContent value="account">
          <SessionsSection />
        </TabsContent>
      </Tabs>
    </Page>
  );
}
