export class ApiError extends Error {
  readonly status: number;
  readonly body: { error?: string } | null;

  constructor(status: number, body: { error?: string } | null) {
    super(body?.error ?? `Request failed (${status})`);
    this.name = "ApiError";
    this.status = status;
    this.body = body;
  }
}

interface ApiOptions {
  /** Attach the CSRF header on non-GET requests. Off only for requests made before a session exists. */
  csrf?: boolean;
  /** Redirect to /login on 401. Off for requests that expect a 401 (login itself). */
  redirectOn401?: boolean;
}

let csrfToken: string | null = null;

/** Forget the cached CSRF token. Call after login or logout changes the session. */
export function resetCsrfToken() {
  csrfToken = null;
}

async function request(method: string, path: string, body: unknown, headers: Headers) {
  if (body !== undefined) headers.set("Content-Type", "application/json");
  headers.set("Accept", "application/json");
  return fetch(path, {
    method,
    headers,
    credentials: "include",
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

async function readBody(res: Response): Promise<unknown> {
  if (res.status === 204) return null;
  const text = await res.text();
  if (!text) return null;
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

async function currentCsrfToken(): Promise<string> {
  if (csrfToken) return csrfToken;
  await api<unknown>("GET", "/api/auth/me");
  if (!csrfToken) throw new ApiError(500, { error: "Server did not provide a CSRF token" });
  return csrfToken;
}

export async function api<T>(
  method: string,
  path: string,
  body?: unknown,
  { csrf = true, redirectOn401 = true }: ApiOptions = {},
): Promise<T> {
  const headers = new Headers();
  const verb = method.toUpperCase();
  if (verb !== "GET" && csrf) headers.set("X-CSRF-Token", await currentCsrfToken());

  const res = await request(verb, path, body, headers);
  const data = await readBody(res);

  if (!res.ok) {
    if (res.status === 401) {
      csrfToken = null;
      if (redirectOn401 && window.location.pathname !== "/login") {
        window.location.assign("/login");
      }
    }
    throw new ApiError(res.status, (data ?? null) as { error?: string } | null);
  }

  if (path === "/api/auth/me" && verb === "GET") {
    const token = (data as { csrf_token?: string } | null)?.csrf_token;
    if (token) csrfToken = token;
  }
  return data as T;
}
