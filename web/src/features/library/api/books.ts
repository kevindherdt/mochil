// features/library/api/books.ts — typed endpoint + zod schema for /api/books, one of the 8 contract-fixtured
// endpoints. Only the fields BookCard actually needs are declared — the real response carries more (path,
// size, modified, etc.) that this screen has no use for yet.
import { z } from "zod";
import { request } from "../../../lib/http";

const readingProgressSchema = z.object({
  fraction: z.number(),
  updated_at: z.number(),
  finished: z.boolean().optional(),
  status: z.string().optional(),
});

const bookSchema = z.object({
  id: z.string(),
  title: z.string(),
  authors: z.array(z.string()),
  series: z.string().optional(),
  series_index: z.number().optional(),
  library_id: z.string(),
  library_kind: z.string(),
  cover_url: z.string(),
  reading_progress: readingProgressSchema.optional(),
});

export type BookInfo = z.infer<typeof bookSchema>;

/** First page only (up to `limit` items) — pagination (X-Next-Cursor) isn't wired yet; see
    docs/rewrite-progress.md's Next action list. */
export async function fetchBooks(libraryId: string, limit = 120): Promise<BookInfo[]> {
  const params = new URLSearchParams({ library: libraryId, limit: String(limit) });
  const raw = await request<unknown>(`/api/books?${params}`);
  return z.array(bookSchema).parse(raw);
}
