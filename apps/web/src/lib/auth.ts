import { queryOptions } from "@tanstack/react-query";

import { api } from "./api";
import type { MeResponse } from "./api-types.gen";

export type Me = MeResponse;

export const meQueryOptions = queryOptions({
  queryKey: ["auth", "me"],
  queryFn: () => api<Me>("GET", "/api/auth/me", undefined, { redirectOn401: false }),
  retry: false,
  staleTime: 60_000,
});
