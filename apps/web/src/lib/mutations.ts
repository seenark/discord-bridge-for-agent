import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { ApiError } from "./api";

/** A function may return null to skip the toast. */
type Message<TData, TVars> = string | ((data: TData, vars: TVars) => string | null);

interface Options<TData, TVars> {
  mutationFn: (vars: TVars) => Promise<TData>;
  /** Query key prefixes to invalidate on success. */
  invalidate?: readonly (readonly unknown[])[];
  success?: Message<TData, TVars>;
  onSuccess?: (data: TData, vars: TVars) => void;
  onError?: (error: unknown) => void;
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError || error instanceof Error) return error.message;
  return "Something went wrong";
}

/** `useMutation` with the app's conventions: invalidate on success, toast both ways. */
export function useApiMutation<TData = unknown, TVars = void>({
  mutationFn,
  invalidate = [],
  success,
  onSuccess,
  onError,
}: Options<TData, TVars>) {
  const queryClient = useQueryClient();
  return useMutation<TData, unknown, TVars>({
    mutationFn,
    onSuccess: async (data, vars) => {
      await Promise.all(invalidate.map((queryKey) => queryClient.invalidateQueries({ queryKey })));
      const message = typeof success === "function" ? success(data, vars) : success;
      if (message) toast.success(message);
      onSuccess?.(data, vars);
    },
    onError: (error) => {
      toast.error(errorMessage(error));
      onError?.(error);
    },
  });
}
