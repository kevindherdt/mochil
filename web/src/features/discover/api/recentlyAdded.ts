// features/discover/api/recentlyAdded.ts — /api/recently-added, the mixed-media row of items the server first saw in
// the last 30 days. The server sorts, groups (episodes of one show, tracks of one album, books of one series) and caps
// the list at 20, so Discover only has to draw the cards and route each tap by library kind.
import * as z from "zod/mini";
import { request } from "../../../lib/http";

const recentlyAddedSchema = z.object({
  id: z.string(),
  library_id: z.string(),
  library_name: z.string(),
  kind: z.string(),
  entry_kind: z.string(),
  title: z.string(),
  subtitle: z.string(),
  artwork_url: z.string(),
  added_at: z.number(),
  count: z.number(),
  item_id: z.optional(z.string()),
});

export type RecentlyAddedItem = z.infer<typeof recentlyAddedSchema>;

export async function fetchRecentlyAdded(limit = 20): Promise<RecentlyAddedItem[]> {
  const params = new URLSearchParams({ limit: String(limit) });
  const raw = await request<unknown>(`/api/recently-added?${params}`);
  return z.array(recentlyAddedSchema).parse(raw);
}
