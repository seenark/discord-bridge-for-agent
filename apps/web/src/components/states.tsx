import { Button } from "@relay/ui/components/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@relay/ui/components/empty";
import { Skeleton } from "@relay/ui/components/skeleton";
import { cn } from "@relay/ui/lib/utils";
import { AlertTriangle, Inbox, RefreshCw } from "lucide-react";
import type { ComponentType, ReactNode } from "react";

import { ApiError } from "@/lib/api";

/** Empty list or nothing to show yet. `action` is an optional call-to-action node. */
export function EmptyState({
  icon: Icon = Inbox,
  title,
  description,
  action,
  className,
}: {
  icon?: ComponentType<{ className?: string }>;
  title: string;
  description?: string;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <Empty className={cn("rounded-2xl border", className)}>
      <EmptyHeader>
        <EmptyMedia variant="icon" className="rounded-xl bg-accent text-accent-foreground">
          <Icon />
        </EmptyMedia>
        <EmptyTitle className="text-base">{title}</EmptyTitle>
        {description && <EmptyDescription>{description}</EmptyDescription>}
      </EmptyHeader>
      {action && <EmptyContent>{action}</EmptyContent>}
    </Empty>
  );
}

/** Request failed. Shows the server's `{error}` message when there is one. */
export function ErrorState({
  error,
  title = "Something went wrong",
  onRetry,
  className,
}: {
  error?: unknown;
  title?: string;
  onRetry?: () => void;
  className?: string;
}) {
  const message =
    error instanceof ApiError || error instanceof Error ? error.message : "Unexpected error.";
  return (
    <Empty className={cn("rounded-2xl border border-destructive/30", className)} role="alert">
      <EmptyHeader>
        <EmptyMedia variant="icon" className="rounded-xl bg-destructive/10 text-destructive">
          <AlertTriangle />
        </EmptyMedia>
        <EmptyTitle className="text-base">{title}</EmptyTitle>
        <EmptyDescription>{message}</EmptyDescription>
      </EmptyHeader>
      {onRetry && (
        <EmptyContent>
          <Button variant="outline" onClick={onRetry}>
            <RefreshCw data-icon="inline-start" />
            Try again
          </Button>
        </EmptyContent>
      )}
    </Empty>
  );
}

/** Full-area loading. Prefer `ListSkeleton` where the shape of the content is known. */
export function LoadingState({ className }: { className?: string }) {
  return (
    <div className={cn("flex flex-col gap-3 p-4", className)} role="status" aria-label="Loading">
      <Skeleton className="h-6 w-40 rounded-lg" />
      <Skeleton className="h-24 w-full rounded-2xl" />
      <Skeleton className="h-24 w-full rounded-2xl" />
    </div>
  );
}

/** Placeholder rows for a list of cards. */
export function ListSkeleton({ rows = 3, className }: { rows?: number; className?: string }) {
  return (
    <div className={cn("flex flex-col gap-3", className)} role="status" aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-24 w-full rounded-2xl" />
      ))}
    </div>
  );
}
