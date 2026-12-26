// features/settings/api/jellyfin.ts — the Jellyfin server connection endpoints (internal/web/jellyfin_source_http.go).
//
// Every response is a summary: the server never returns an access token, device id or Jellyfin user id. A Jellyfin
// 401/403 is answered as 502 with `code: "jellyfin_reauth"`, never as a Mochil 401, so lib/http does not treat an
// expired Jellyfin token as a Mochil session expiry.
import * as z from "zod/mini";
import { HttpError, request } from "../../../lib/http";

const connectionStatusSchema = z.enum(["connected", "reauth", "unreachable"]);

const connectionSchema = z.looseObject({
  id: z.string(),
  name: z.string(),
  server_url: z.string(),
  jellyfin_user_name: z.string(),
  status: connectionStatusSchema,
  unsupported_view_count: z.number(),
  created_at: z.string(),
  last_verified_at: z.string(),
});

const listSchema = z.looseObject({
  items: z.array(connectionSchema),
});

const quickConnectStateSchema = z.enum(["pending", "authorized", "expired", "failed"]);

const quickConnectSchema = z.looseObject({
  pending_id: z.string(),
  code: z.string(),
  status: quickConnectStateSchema,
  connection_id: z.optional(z.string()),
  expires_at: z.string(),
  error: z.optional(z.string()),
});

export type JellyfinConnectionStatus = z.infer<typeof connectionStatusSchema>;
export type JellyfinConnection = z.infer<typeof connectionSchema>;
export type JellyfinQuickConnectState = z.infer<typeof quickConnectStateSchema>;
export type JellyfinQuickConnect = z.infer<typeof quickConnectSchema>;

export async function fetchJellyfinConnections(): Promise<JellyfinConnection[]> {
  const raw = await request<unknown>("/api/jellyfin/connections");
  return listSchema.parse(raw).items;
}

export async function addJellyfinConnection(input: {
  serverUrl: string;
  username: string;
  password: string;
}): Promise<JellyfinConnection> {
  const raw = await request<unknown>("/api/jellyfin/connections", {
    method: "POST",
    body: { server_url: input.serverUrl, username: input.username, password: input.password },
  });
  return connectionSchema.parse(raw);
}

export async function renameJellyfinConnection(id: string, name: string): Promise<JellyfinConnection> {
  const raw = await request<unknown>(`/api/jellyfin/connections/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: { name },
  });
  return connectionSchema.parse(raw);
}

export async function removeJellyfinConnection(id: string): Promise<void> {
  await request<unknown>(`/api/jellyfin/connections/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export async function refreshJellyfinConnection(id: string): Promise<JellyfinConnection> {
  const raw = await request<unknown>(`/api/jellyfin/connections/${encodeURIComponent(id)}/refresh`, {
    method: "POST",
  });
  return connectionSchema.parse(raw);
}

/** Starts a Quick Connect pairing. The server keeps Jellyfin's secret; the browser gets only the pending id, code
 *  and expiry. `connectionId` marks a re-auth of an existing connection so its id and device id stay stable. */
export async function startJellyfinQuickConnect(input: {
  serverUrl: string;
  connectionId?: string;
}): Promise<JellyfinQuickConnect> {
  const body: { server_url: string; connection_id?: string } = { server_url: input.serverUrl };
  if (input.connectionId !== undefined && input.connectionId !== "") body.connection_id = input.connectionId;
  const raw = await request<unknown>("/api/jellyfin/connections/quick-connect", { method: "POST", body });
  return quickConnectSchema.parse(raw);
}

/** Polls a pending Quick Connect attempt: `pending`, `authorized` with connection_id, `expired` or `failed`. */
export async function fetchJellyfinQuickConnectStatus(pendingId: string): Promise<JellyfinQuickConnect> {
  const raw = await request<unknown>(
    `/api/jellyfin/connections/quick-connect/${encodeURIComponent(pendingId)}`,
  );
  return quickConnectSchema.parse(raw);
}

export async function cancelJellyfinQuickConnect(pendingId: string): Promise<void> {
  await request<unknown>(`/api/jellyfin/connections/quick-connect/${encodeURIComponent(pendingId)}`, {
    method: "DELETE",
  });
}

/** True when the server answered that Quick Connect is disabled there (401/403 from Jellyfin, never a Mochil 401). */
export function isQuickConnectDisabledError(error: unknown): boolean {
  if (!(error instanceof HttpError)) return false;
  try {
    const parsed = JSON.parse(error.message) as { code?: unknown };
    return parsed.code === "jellyfin_quick_connect_disabled";
  } catch {
    return false;
  }
}
