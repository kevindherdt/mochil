// lib/http — the one fetch wrapper (plan docs/rewrite-plan.md §5.2). Every feature's api/ module calls this
// instead of fetch() directly, so CSRF and session-expiry handling exist in exactly one place.
export class HttpError extends Error {
  readonly status: number;
  readonly path: string;

  constructor(status: number, path: string, message: string) {
    super(message);
    this.name = "HttpError";
    this.status = status;
    this.path = path;
  }
}

let csrfToken: string | null = null;

function readCsrfFromDocument(): string | null {
  const meta = document.querySelector('meta[name="csrf-token"]');
  return meta?.getAttribute("content") ?? null;
}

export interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  signal?: AbortSignal;
}

/**
 * Fetches `path` against the same origin, attaches CSRF for mutating requests, and redirects to /login on a 401 —
 * the one place that handles session expiry, so screens never duplicate that logic (plan §5.2).
 */
export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? "GET";
  const headers: Record<string, string> = { Accept: "application/json" };

  if (method !== "GET") {
    csrfToken ??= readCsrfFromDocument();
    if (csrfToken) headers["X-CSRF-Token"] = csrfToken;
  }

  const init: RequestInit = { method, headers, credentials: "same-origin" };
  if (options.body !== undefined) {
    headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(options.body);
  }
  if (options.signal !== undefined) {
    init.signal = options.signal;
  }

  const response = await fetch(path, init);

  if (response.status === 401) {
    const returnTo = encodeURIComponent(window.location.pathname + window.location.search);
    window.location.assign(`/login?return=${returnTo}`);
    throw new HttpError(401, path, "session expired");
  }

  if (!response.ok) {
    const text = await response.text().catch(() => "");
    throw new HttpError(response.status, path, text || response.statusText);
  }

  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}
