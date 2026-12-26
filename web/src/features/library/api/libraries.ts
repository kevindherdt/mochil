// features/library/api/libraries.ts — typed endpoint + zod schema for /api/libraries, one of the 8
// contract-fixtured endpoints (internal/web/contract_fixtures_test.go) — the real server's response shape is
// pinned by that fixture, so this schema should never drift from reality silently.
import * as z from "zod/mini";
import { request } from "../../../lib/http";

const librarySchema = z.object({
  id: z.string(),
  name: z.string(),
  kind: z.string(),
  count: z.number(),
  metadata_provider: z.optional(z.string()),
  // Present only on server-side Jellyfin views; they let the client collapse all views of one connection into a
  // single shelf row without inventing a connection-level library id.
  jellyfin_connection_id: z.optional(z.string()),
  jellyfin_connection_name: z.optional(z.string()),
  // Present only on an untyped Jellyfin view whose kind was inferred from its items; the web app labels it
  // Files and draws its items as filename cards instead of poster cards.
  jellyfin_inferred_kind: z.optional(z.boolean()),
  // Ready for H2's two virtual favorite libraries per connection (Favorite movies / Favorite shows): the hub's
  // Favorites section draws these before Movies/Shows. Absent until the server starts sending it.
  jellyfin_favorite: z.optional(z.boolean()),
});

export type LibraryInfo = z.infer<typeof librarySchema>;

export async function fetchLibraries(): Promise<LibraryInfo[]> {
  const raw = await request<unknown>("/api/libraries");
  return z.array(librarySchema).parse(raw);
}
