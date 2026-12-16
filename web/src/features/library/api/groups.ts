// features/library/api/groups.ts — typed endpoints for /api/series and /api/authors (the grouped browse lists).
// Shapes verified against the LIVE dev box, not just the fixtures: /api/authors is one of the 8 contract-fixtured
// endpoints (contracts/api/authors.json), /api/series is not, so its shape was read from a real signed-in call
// (`[{library_id, library_name, name, authors[], bucket, count, cover_url}]`) before this schema was written.
import * as z from "zod/mini";
import { requestEnvelope } from "../../../lib/http";

const groupSchema = z.object({
  library_id: z.string(),
  library_name: z.string(),
  name: z.string(),
  /** Only series carry authors (the representative book's credits); authors have none. */
  authors: z.optional(z.array(z.string())),
  bucket: z.optional(z.string()),
  count: z.number(),
  cover_url: z.optional(z.string()),
  unsorted: z.optional(z.boolean()),
});

export type GroupInfo = z.infer<typeof groupSchema>;
export type GroupKind = "series" | "authors";

export const GROUP_PAGE_SIZE = 120;

export interface GroupPage {
  items: GroupInfo[];
  /** The server's cursor for the next window of this exact view, or null at the end of the list. */
  nextCursor: string | null;
}

export interface GroupFetchOptions {
  q?: string | undefined;
  cursor?: string | null | undefined;
  limit?: number | undefined;
}

export async function fetchGroups(
  kind: GroupKind,
  libraryId: string,
  options: GroupFetchOptions = {},
): Promise<GroupPage> {
  const { q = "", cursor, limit = GROUP_PAGE_SIZE } = options;
  const params = new URLSearchParams({ library: libraryId, limit: String(limit) });
  if (q !== "") params.set("q", q);
  if (cursor !== null && cursor !== undefined && cursor !== "") params.set("cursor", cursor);
  const envelope = await requestEnvelope<unknown>(`/api/${kind}?${params}`);
  const items = z.array(groupSchema).parse(envelope.data);
  return { items, nextCursor: envelope.nextCursor };
}
