import { queryOptions } from "@tanstack/react-query";

import { api } from "./api";

/** Shape of GET /api/auth/me that the shell depends on. */
export interface Me {
  csrf_token: string;
}

export const meQueryOptions = queryOptions({
  queryKey: ["auth", "me"],
  queryFn: () => api<Me>("GET", "/api/auth/me", undefined, { redirectOn401: false }),
  retry: false,
  staleTime: 60_000,
});
