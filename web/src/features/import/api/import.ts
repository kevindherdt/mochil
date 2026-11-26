// features/import/api/import.ts — what the drop folder holds, as the server sees it.
//
// The server reads the drop folder and proposes a book for each file: a status (new, new volume, possible duplicate,
// already in library), the title/author/series it guessed, and whatever conflicts it noticed. This module only describes
// that reply — nothing here writes anything. Copying is a separate, deliberate step (`managed-ingest`), and the reason
// Import exists as a screen at all is that nothing moves until a person has read the list.
import { z } from "zod";
import { request } from "../../../lib/http";

const proposal = z.object({
  title: z.string().optional().default(""),
  authors: z.array(z.string()).optional().default([]),
  series: z.string().optional().default(""),
  series_index: z.number().nullable().optional(),
  conflicts: z.array(z.string()).optional().default([]),
  evidence: z
    .array(z.object({ field: z.string(), confidence: z.string().optional().default("") }))
    .optional()
    .default([]),
});

export const importRow = z.object({
  source_path: z.string(),
  status: z.string(),
  proposal: proposal.optional(),
  existing: z.object({ title: z.string().optional().default("") }).nullable().optional(),
  copied: z.boolean().optional().default(false),
  target: z.string().optional().default(""),
  destination: z.string().optional().default(""),
});

export type ImportRow = z.infer<typeof importRow>;

const destination = z.object({ id: z.string(), name: z.string() });

const page = z.object({
  enabled: z.boolean().optional().default(true),
  incoming_directory: z.string().optional().default(""),
  managed_directory: z.string().optional().default(""),
  managed_library: z.object({ id: z.string(), name: z.string() }).nullable().optional(),
  destinations: z.array(destination).optional().default([]),
  items: z.array(importRow),
  next_cursor: z.string().optional().default(""),
  scanned: z.number().optional().default(0),
});

export type ImportPage = z.infer<typeof page>;

/**
 * The filters the server understands, in the order the screen shows them. `statuses` is the wire value of `?status=`;
 * "Everything" sends an empty one. Kept here rather than in the screen because it is part of the API's contract.
 */
export const IMPORT_FILTERS: { id: string; label: string; statuses: string }[] = [
  { id: "fresh", label: "New", statuses: "new,new_volume" },
  { id: "new", label: "New series", statuses: "new" },
  { id: "new_volume", label: "New volumes", statuses: "new_volume" },
  { id: "possible", label: "Possible duplicates", statuses: "possible" },
  { id: "in_library", label: "Already in library", statuses: "in_library" },
  { id: "all", label: "Everything", statuses: "" },
];

/** How a row's status reads to a person. Unknown values fall back to the wire value rather than disappearing. */
export const STATUS_TEXT: Record<string, string> = {
  new: "New",
  new_volume: "New volume",
  possible: "Possible duplicate",
  in_library: "Already in library",
};

export interface ImportQuery {
  library: string;
  naming: string;
  filter: string;
  cursor?: string;
}

export async function fetchImportPage({ library, naming, filter, cursor }: ImportQuery): Promise<ImportPage> {
  const statuses = IMPORT_FILTERS.find((entry) => entry.id === filter)?.statuses ?? "";
  const params = new URLSearchParams({ library, naming, status: statuses, limit: "100" });
  if (cursor) params.set("cursor", cursor);
  return page.parse(await request<unknown>(`/api/metadata/editor/import?${params.toString()}`));
}

const library = z.object({ id: z.string(), name: z.string(), kind: z.string() });

/** Only shelves that hold publications: a video library has nothing to sort a book into. */
export const PUBLICATION_KINDS = new Set(["books", "comics", "manga", "mixed", "light-novels", "calibre", "audiobooks"]);

export async function fetchImportLibraries() {
  const rows = z.array(library).parse(await request<unknown>("/api/libraries"));
  return rows.filter((entry) => PUBLICATION_KINDS.has(entry.kind));
}
