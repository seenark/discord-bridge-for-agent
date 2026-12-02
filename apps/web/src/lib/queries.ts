import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";

import { api } from "./api";
import type {
  AuditListResponse,
  CategoryListResponse,
  JobDetail,
  JobListResponse,
  JobState,
  KeyListResponse,
  MappingListResponse,
  SettingsResponse,
  StatusResponse,
} from "./api-types.gen";
import { PENDING_STATES } from "./format";

export const POLL_MS = 10_000;
export const PAGE_SIZE = 30;

export const statusQuery = queryOptions({
  queryKey: ["status"],
  queryFn: () => api<StatusResponse>("GET", "/api/status"),
  refetchInterval: POLL_MS,
});

export const pendingJobsQuery = queryOptions({
  queryKey: ["jobs", "pending"],
  queryFn: () =>
    api<JobListResponse>("GET", `/api/jobs?state=${PENDING_STATES.join(",")}&limit=200`),
  refetchInterval: POLL_MS,
  refetchOnWindowFocus: "always",
});

export const jobQuery = (id: number) =>
  queryOptions({
    queryKey: ["jobs", "detail", id],
    queryFn: () => api<JobDetail>("GET", `/api/jobs/${id}`),
  });

/** `states` empty means every state. */
export const historyQuery = (states: JobState[]) =>
  infiniteQueryOptions({
    queryKey: ["jobs", "history", states.join(",")],
    queryFn: ({ pageParam }) => {
      const qs = new URLSearchParams({ limit: String(PAGE_SIZE) });
      if (states.length) qs.set("state", states.join(","));
      if (pageParam) qs.set("before_id", String(pageParam));
      return api<JobListResponse>("GET", `/api/jobs?${qs}`);
    },
    initialPageParam: 0,
    getNextPageParam: (last) => last.next_before_id ?? undefined,
  });

export const settingsQuery = queryOptions({
  queryKey: ["settings"],
  queryFn: () => api<SettingsResponse>("GET", "/api/settings"),
});

export const mappingsQuery = queryOptions({
  queryKey: ["mappings"],
  queryFn: () => api<MappingListResponse>("GET", "/api/mappings"),
});

export const categoriesQuery = queryOptions({
  queryKey: ["categories"],
  queryFn: () => api<CategoryListResponse>("GET", "/api/categories"),
});

export const keysQuery = queryOptions({
  queryKey: ["keys"],
  queryFn: () => api<KeyListResponse>("GET", "/api/keys"),
});

export const auditQuery = infiniteQueryOptions({
  queryKey: ["audit"],
  queryFn: ({ pageParam }) => {
    const qs = new URLSearchParams({ limit: String(PAGE_SIZE) });
    if (pageParam) qs.set("before_id", String(pageParam));
    return api<AuditListResponse>("GET", `/api/audit?${qs}`);
  },
  initialPageParam: 0,
  getNextPageParam: (last) => last.next_before_id ?? undefined,
});
