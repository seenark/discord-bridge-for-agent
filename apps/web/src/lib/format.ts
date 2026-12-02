import type { JobState } from "./api-types.gen";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** Compact age such as "just now", "5m", "3h", "2d". */
export function timeAgo(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return "";
  const diff = now - new Date(iso).getTime();
  if (diff < MINUTE) return "just now";
  if (diff < HOUR) return `${Math.floor(diff / MINUTE)}m`;
  if (diff < DAY) return `${Math.floor(diff / HOUR)}h`;
  if (diff < 30 * DAY) return `${Math.floor(diff / DAY)}d`;
  return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return "";
  return new Date(iso).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

export function pluralize(n: number, one: string, many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`;
}

export const STATE_LABEL: Record<JobState, string> = {
  awaiting_project: "Needs project",
  pending: "Queued",
  claimed: "Agent working",
  needs_decision: "Needs decision",
  awaiting_approval: "Awaiting approval",
  done: "Done",
  discarded: "Discarded",
  skipped: "Skipped",
  stalled: "Stalled",
};

/** States that need the owner. Matches the Pending page filter. */
export const PENDING_STATES: JobState[] = [
  "awaiting_approval",
  "needs_decision",
  "stalled",
  "awaiting_project",
];

export function humanize(snake: string): string {
  return snake.replaceAll("_", " ");
}

const REPO_RE = /^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/;
export function isRepo(value: string): boolean {
  return REPO_RE.test(value);
}
