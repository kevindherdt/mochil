// features/discover/api/reading.ts — /api/reading, one of the 8 contract-fixtured endpoints: the signed-in
// account's in-progress books, each carrying the same book fields a card needs plus the fraction read.
import * as z from "zod/mini";
import { request } from "../../../lib/http";

const readingItemSchema = z.object({
  id: z.string(),
  title: z.string(),
  authors: z._default(z.array(z.string()), []),
  series: z.optional(z.string()),
  series_index: z.optional(z.number()),
  library_id: z.string(),
  library_kind: z.string(),
  cover_url: z.string(),
  read_url: z.optional(z.string()),
  fraction: z.number(),
  updated_at: z.number(),
});

export type ReadingItem = z.infer<typeof readingItemSchema>;

export async function fetchContinueReading(limit = 20): Promise<ReadingItem[]> {
  const params = new URLSearchParams({ limit: String(limit) });
  const raw = await request<unknown>(`/api/reading?${params}`);
  return z.array(readingItemSchema).parse(raw);
}
