import { Badge } from "@relay/ui/components/badge";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@relay/ui/components/dropdown-menu";
import { Separator } from "@relay/ui/components/separator";
import { cn } from "@relay/ui/lib/utils";
import { Link, useMatchRoute } from "@tanstack/react-router";
import { History, Inbox, KeyRound, MoreHorizontal, ScrollText, Settings } from "lucide-react";
import type { ComponentType, ReactNode } from "react";

import { Wordmark } from "@/components/logo";
import { ModeToggle } from "@/components/mode-toggle";

type NavTo = "/" | "/history" | "/settings" | "/keys" | "/audit";

interface NavItem {
  to: NavTo;
  label: string;
  icon: ComponentType<{ className?: string }>;
}

const primaryNav: NavItem[] = [
  { to: "/", label: "Pending", icon: Inbox },
  { to: "/history", label: "History", icon: History },
  { to: "/settings", label: "Settings", icon: Settings },
];
const moreNav: NavItem[] = [
  { to: "/keys", label: "API keys", icon: KeyRound },
  { to: "/audit", label: "Audit log", icon: ScrollText },
];

function useIsActive() {
  const match = useMatchRoute();
  return (to: NavTo) => Boolean(match({ to, fuzzy: to !== "/" }));
}

function CountBadge({ count }: { count?: number }) {
  if (!count) return null;
  return (
    <Badge className="h-5 min-w-5 justify-center rounded-full px-1.5 tabular-nums">
      {count > 99 ? "99+" : count}
    </Badge>
  );
}

function Sidebar({ pendingCount }: { pendingCount?: number }) {
  const isActive = useIsActive();
  return (
    <aside className="bg-sidebar text-sidebar-foreground hidden w-64 shrink-0 flex-col border-r md:flex">
      <div className="px-5 py-6">
        <Wordmark />
      </div>
      <nav aria-label="Main" className="flex flex-1 flex-col gap-1 px-3">
        {[...primaryNav, ...moreNav].map(({ to, label, icon: Icon }) => (
          <Link
            key={to}
            to={to}
            className={cn(
              "flex h-10 items-center gap-3 rounded-xl px-3 text-sm font-medium transition-colors",
              "hover:bg-sidebar-accent/60 active:scale-[0.98]",
              isActive(to) && "bg-sidebar-accent text-sidebar-accent-foreground",
            )}
          >
            <Icon className="size-[18px]" />
            <span className="flex-1">{label}</span>
            {to === "/" && <CountBadge count={pendingCount} />}
          </Link>
        ))}
      </nav>
      <Separator />
      <div className="flex items-center justify-between px-5 py-4">
        <span className="text-muted-foreground text-xs">Theme</span>
        <ModeToggle />
      </div>
    </aside>
  );
}

function BottomNav({ pendingCount }: { pendingCount?: number }) {
  const isActive = useIsActive();
  const moreActive = moreNav.some((item) => isActive(item.to));
  const tab =
    "relative flex h-14 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] font-medium transition-colors active:scale-95";

  return (
    <nav
      aria-label="Main"
      className="bg-background/90 fixed inset-x-0 bottom-0 z-40 flex border-t pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden"
    >
      {primaryNav.map(({ to, label, icon: Icon }) => (
        <Link
          key={to}
          to={to}
          className={cn(tab, isActive(to) ? "text-primary" : "text-muted-foreground")}
        >
          <span className="relative">
            <Icon className="size-5" />
            {to === "/" && pendingCount ? (
              <span className="absolute -top-1.5 -right-3">
                <CountBadge count={pendingCount} />
              </span>
            ) : null}
          </span>
          {label}
        </Link>
      ))}
      <DropdownMenu>
        <DropdownMenuTrigger
          className={cn(tab, moreActive ? "text-primary" : "text-muted-foreground")}
          aria-label="More"
        >
          <MoreHorizontal className="size-5" />
          More
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" side="top">
          {moreNav.map(({ to, label, icon: Icon }) => (
            <DropdownMenuItem key={to} render={<Link to={to} />}>
              <Icon />
              {label}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </nav>
  );
}

/**
 * Authenticated frame: sidebar on desktop, bottom navigation on mobile.
 * `pendingCount` drives the Pending badge; omit it to show none.
 */
export function AppShell({
  pendingCount,
  children,
}: {
  pendingCount?: number;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-svh">
      <Sidebar pendingCount={pendingCount} />
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center justify-between border-b px-4 py-3 md:hidden">
          <Wordmark />
          <ModeToggle />
        </div>
        <main className="flex-1 pb-20 md:pb-0">{children}</main>
      </div>
      <BottomNav pendingCount={pendingCount} />
    </div>
  );
}
