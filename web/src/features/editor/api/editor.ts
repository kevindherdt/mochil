// features/editor/api/editor.ts — the library editor's metadata table.
//
// The server side already exists and is the same API the legacy editor used (internal/web/library_editor.go):
//
//   GET  /api/metadata/editor/books?library=&q=&filter=&sort=&dir=&offset=&limit=
//        → { items[], total, library_total, counts{}, collections[], columns[], hardcover_sync }
//   POST /api/metadata/editor/edit   { library, changes: {bookId: {field: value}}, preview: true|false }
//        preview → { changes: [{book, title, field, from, to}] }   (nothing written)
//        apply   → { changed, undo }                               (undo token)
//   POST /api/metadata/editor/undo   { library, undo }
//
// Searching, filtering and sorting are all done server-side, over the whole library rather than the page in front of
// you. That is the difference between an editor and a table, and it is why none of the three happens client-side here.
import * as z from "zod/mini";
import { request } from "../../../lib/http";

/** A candidate from the metadata provider, as the server sends it (enrichment.Suggestion plus a score). */
export interface EditorMatch {
  title: string;
  authors: string[];
  year: number;
  /** The provider's series name, "" when it does not know one. Carried so a *wrong* series can be renamed, not only an
   *  empty one filled. */
  series: string;
  /** The provider's position in that series, undefined when it does not say. */
  seriesIndex: number | undefined;
  overview: string;
  provider: string;
  providerId: string;
  score: number;
}

export interface EditorBook {
  id: string;
  title: string;
  authors: string[];
  series: string;
  seriesIndex: number | undefined;
  format: string;
  tags: string[];
  publisher: string;
  published: string;
  language: string;
  /** Already stars, 0–5: the server divides the stored 0–10 before sending. Never halve it again. */
  rating: number;
  description: string;
  identifiers: string;
  titleSort: string;
  authorSort: string;
  path: string;
  edited: boolean;
  issues: string[];
  custom: Record<string, string>;
  // Read-only columns, straight from the server's row (see references/api.md).
  collections: string[];
  /** 0–1. */
  progress: number;
  /** 0 means "not counted yet", not "zero words". */
  words: number;
  pages: number;
  isbnFound: string;
  isbnNote: string;
  match: EditorMatch | undefined;
  matchClear: boolean;
  matchNote: string;
  hardcover: string;
  hardcoverNote: string;
}

const bookSchema = z.looseObject({
  id: z.string(),
  title: z.optional(z.string()),
  authors: z.optional(z.nullable(z.array(z.string()))),
  series: z.optional(z.string()),
  series_index: z.optional(z.nullable(z.number())),
  format: z.optional(z.string()),
  tags: z.optional(z.nullable(z.array(z.string()))),
  publisher: z.optional(z.string()),
  published: z.optional(z.string()),
  language: z.optional(z.string()),
  rating: z.optional(z.number()),
  description: z.optional(z.string()),
  identifiers: z.optional(z.string()),
  title_sort: z.optional(z.string()),
  author_sort: z.optional(z.string()),
  path: z.optional(z.string()),
  edited: z.optional(z.boolean()),
  issues: z.optional(z.nullable(z.array(z.string()))),
  custom: z.optional(z.nullable(z.record(z.string(), z.string()))),
  collections: z.optional(z.nullable(z.array(z.string()))),
  progress: z.optional(z.nullable(z.number())),
  words: z.optional(z.nullable(z.number())),
  pages: z.optional(z.nullable(z.number())),
  isbn_found: z.optional(z.nullable(z.string())),
  isbn_note: z.optional(z.nullable(z.string())),
  match: z.optional(
    z.nullable(
      z.looseObject({
        title: z.optional(z.string()),
        authors: z.optional(z.nullable(z.array(z.string()))),
        year: z.optional(z.nullable(z.number())),
        series: z.optional(z.nullable(z.string())),
        series_index: z.optional(z.nullable(z.number())),
        overview: z.optional(z.nullable(z.string())),
        provider: z.optional(z.nullable(z.string())),
        provider_id: z.optional(z.nullable(z.string())),
        score: z.optional(z.nullable(z.number())),
      }),
    ),
  ),
  match_clear: z.optional(z.nullable(z.boolean())),
  match_note: z.optional(z.nullable(z.string())),
  hardcover: z.optional(z.nullable(z.string())),
  hardcover_note: z.optional(z.nullable(z.string())),
});

const columnSchema = z.looseObject({
  name: z.optional(z.string()),
  label: z.optional(z.string()),
});

const transferTargetSchema = z.looseObject({ id: z.optional(z.string()), name: z.optional(z.string()) });

const pageSchema = z.looseObject({
  items: z.optional(z.nullable(z.array(bookSchema))),
  total: z.optional(z.number()),
  library_total: z.optional(z.number()),
  counts: z.optional(z.nullable(z.record(z.string(), z.number()))),
  columns: z.optional(z.nullable(z.array(columnSchema))),
  transfer_to: z.optional(z.nullable(z.array(transferTargetSchema))),
});

export interface EditorPage {
  items: EditorBook[];
  total: number;
  libraryTotal: number;
  counts: Record<string, number>;
  columns: { name: string; label: string }[];
  transferTo: TransferTarget[];
}

/** Another library books can be moved or copied into. */
export interface TransferTarget {
  id: string;
  name: string;
}

/** The fields the table lets you write. The same names the server validates; anything else is rejected. */
export const EDITOR_FIELDS = [
  "title",
  "authors",
  "series",
  "series_index",
  "publisher",
  "published",
  "language",
  "tags",
  "identifiers",
  "description",
  "title_sort",
  "author_sort",
] as const;

export type EditorField = (typeof EDITOR_FIELDS)[number];

/** Human labels, used by the bulk-edit picker and the details pane, so neither invents its own wording. */
export const FIELD_LABELS: Record<EditorField, string> = {
  title: "Title",
  authors: "Authors",
  series: "Series",
  series_index: "Series position",
  publisher: "Publisher",
  published: "Year",
  language: "Language",
  tags: "Tags",
  identifiers: "Identifiers",
  description: "Description",
  title_sort: "Title sort",
  author_sort: "Author sort",
};

/** Fields Calibre owns. Writing them from Mochil is refused with a 409 (internal/web/library_editor.go's
 *  `calibreOwnedFields`) because Calibre would overwrite them on its next save — so the table must not offer them. */
export const CALIBRE_OWNED_FIELDS: readonly EditorField[] = ["title", "authors", "series", "series_index", "identifiers"];

/** Which of a library's fields this editor may write. A Calibre library keeps its own metadata. */
export function editableFieldsFor(sourceType: string): readonly EditorField[] {
  return sourceType === "calibre" ? EDITOR_FIELDS.filter((field) => !CALIBRE_OWNED_FIELDS.includes(field)) : EDITOR_FIELDS;
}

/** "1996-12-15T18:29:17+00:00" → "1996". The stored value is a full timestamp; the column reads as a year, like
 *  Calibre's. Anything that does not look like a date is passed through, because some books carry "2015" or "" there. */
export function yearOf(published: string): string {
  const match = /^(\d{4})-\d{2}-\d{2}/.exec(published);
  if (match === null) return published;
  const year = match[1] ?? "";
  // The server writes Go's zero date for a book with no publication date; "0101" is not a year anyone wants to see.
  return Number(year) < 1000 ? "" : year;
}

/** The server's sort key for a column — not always the field name ("author", "number"). See library_editor_sort.go. */
export function sortKeyFor(column: string): string {
  if (column === "authors") return "author";
  if (column === "series_index") return "number";
  return column;
}

/** A book's editable value for one field, in the form the field displays and round-trips (authors with " & "). */
export function valueOf(book: EditorBook, field: EditorField): string {
  switch (field) {
    case "title":
      return book.title;
    case "authors":
      return book.authors.join(" & ");
    case "series":
      return book.series;
    case "series_index":
      return book.seriesIndex === undefined ? "" : String(book.seriesIndex);
    case "publisher":
      return book.publisher;
    case "published":
      return yearOf(book.published);
    case "language":
      return book.language;
    case "tags":
      return book.tags.join(", ");
    case "identifiers":
      return book.identifiers;
    case "description":
      return book.description;
    case "title_sort":
      return book.titleSort;
    case "author_sort":
      return book.authorSort;
  }
}

export interface EditorQuery {
  library: string;
  q: string;
  filter: string;
  /** A collection id, or "" for the whole library. */
  collection: string;
  sort: string;
  dir: "asc" | "desc";
  offset: number;
  /** A page size, or "all" for the whole matching set (the server caps it; see fetchAllEditorBooks). */
  limit: number | "all";
}

export async function fetchEditorBooks(query: EditorQuery, signal?: AbortSignal): Promise<EditorPage> {
  const params = new URLSearchParams({
    library: query.library,
    offset: String(query.offset),
    limit: String(query.limit),
    sort: query.sort,
    dir: query.dir,
  });
  if (query.q !== "") params.set("q", query.q);
  if (query.filter !== "") params.set("filter", query.filter);
  if (query.collection !== "") params.set("collection", query.collection);
  const raw = await request<unknown>(`/api/metadata/editor/books?${params}`, signal === undefined ? {} : { signal });
  const parsed = pageSchema.parse(raw);
  return {
    total: parsed.total ?? 0,
    libraryTotal: parsed.library_total ?? parsed.total ?? 0,
    counts: parsed.counts ?? {},
    columns: (parsed.columns ?? []).map((column) => ({
      name: column.name ?? "",
      label: column.label ?? column.name ?? "",
    })),
    transferTo: (parsed.transfer_to ?? []).map((target) => ({ id: target.id ?? "", name: target.name ?? "" })),
    items: (parsed.items ?? []).map((book): EditorBook => ({
      id: book.id,
      title: book.title ?? "",
      authors: book.authors ?? [],
      series: book.series ?? "",
      seriesIndex: book.series_index ?? undefined,
      format: book.format ?? "",
      tags: book.tags ?? [],
      publisher: book.publisher ?? "",
      published: book.published ?? "",
      language: book.language ?? "",
      rating: book.rating ?? 0,
      description: book.description ?? "",
      identifiers: book.identifiers ?? "",
      titleSort: book.title_sort ?? "",
      authorSort: book.author_sort ?? "",
      path: book.path ?? "",
      edited: book.edited === true,
      issues: book.issues ?? [],
      custom: book.custom ?? {},
      collections: book.collections ?? [],
      progress: book.progress ?? 0,
      words: book.words ?? 0,
      pages: book.pages ?? 0,
      isbnFound: book.isbn_found ?? "",
      isbnNote: book.isbn_note ?? "",
      match:
        book.match === null || book.match === undefined
          ? undefined
          : {
              title: book.match.title ?? "",
              authors: book.match.authors ?? [],
              year: book.match.year ?? 0,
              series: book.match.series ?? "",
              seriesIndex: book.match.series_index ?? undefined,
              overview: book.match.overview ?? "",
              provider: book.match.provider ?? "",
              providerId: book.match.provider_id ?? "",
              score: book.match.score ?? 0,
            },
      matchClear: book.match_clear === true,
      matchNote: book.match_note ?? "",
      hardcover: book.hardcover ?? "",
      hardcoverNote: book.hardcover_note ?? "",
    })),
  };
}

/** `changes` is keyed by book id, then field name — exactly what the server expects. */
export type EditorChanges = Record<string, Partial<Record<EditorField, string>>>;

/** The deterministic cleanup rules' answer: staged-shaped changes, grouped by the rule that decided them. */
export interface EditorTidy {
  changes: EditorChanges;
  groups: { rule: string; count: number }[];
  books: number;
  unsure: number;
}

/**
 * Asks the server which rows the cleanup rules would change, and to what.
 *
 * The rules are deterministic (internal/metadata/tidying.go), so this is a read: nothing is written, and the answer is
 * the same every time it is asked. The result is already in the shape `stage` takes, which is why the panel can hand it
 * straight to the review the editor already has.
 */
export async function tidyBooks(libraryId: string, ids: string[]): Promise<EditorTidy> {
  return request<EditorTidy>("/api/metadata/editor/tidy", { method: "POST", body: { library: libraryId, ids } });
}

export interface EditorChange {
  book: string;
  title: string;
  field: string;
  from: string;
  to: string;
  /** The tool that proposed this change, set client-side from EditorSources. Absent for a typed cell or a bulk edit. */
  source?: string;
}

const changeSchema = z.looseObject({
  book: z.optional(z.string()),
  title: z.optional(z.string()),
  field: z.optional(z.string()),
  from: z.optional(z.string()),
  to: z.optional(z.string()),
});

/** What applying the pending changes would do, without doing it. */
export async function previewChanges(libraryId: string, changes: EditorChanges, reset: string[] = []): Promise<EditorChange[]> {
  const raw = await request<{ changes?: unknown }>("/api/metadata/editor/edit", {
    method: "POST",
    body: { library: libraryId, changes, reset, preview: true },
  });
  return z
    .array(changeSchema)
    .parse(raw.changes ?? [])
    .map((change) => ({
      book: change.book ?? "",
      title: change.title ?? "",
      field: change.field ?? "",
      from: change.from ?? "",
      to: change.to ?? "",
    }));
}

export interface ApplyResult {
  changed: number;
  undo: string;
}

export async function applyChanges(libraryId: string, changes: EditorChanges, reset: string[] = []): Promise<ApplyResult> {
  const raw = await request<{ changed?: number; undo?: string }>("/api/metadata/editor/edit", {
    method: "POST",
    body: { library: libraryId, changes, reset, preview: false },
  });
  return { changed: raw.changed ?? 0, undo: raw.undo ?? "" };
}

export async function undoChanges(libraryId: string, token: string): Promise<void> {
  await request<unknown>("/api/metadata/editor/undo", { method: "POST", body: { library: libraryId, undo: token } });
}

/** One book's outcome from writing metadata files. `written` and `exists` mean the folder is fine as it is. */
export interface MetadataFileResult {
  id: string;
  title: string;
  status: "written" | "exists" | "failed";
  sidecar: string;
  message: string;
}

export interface MetadataFileOutcome {
  results: MetadataFileResult[];
  summary: { written: number; exists: number; failed: number };
}

/**
 * Write the metadata Mochil already stores back out beside the books, so a program that is not Mochil reads it: Calibre
 * picks up `metadata.opf` when a folder is added, which is the whole point of "fix it here, drag it into Calibre".
 *
 * This writes what is *saved*, not what is pending, and it never touches a Calibre library — the server refuses those,
 * because the folder and the sidecar in it belong to Calibre. `embed` also writes the fields into the EPUB itself.
 */
export async function writeMetadataFiles(
  libraryId: string,
  ids: string[],
  options: { embed: boolean; overwrite: boolean },
): Promise<MetadataFileOutcome> {
  const raw = await request<{
    results?: { id?: string; title?: string; status?: string; sidecar?: string; message?: string }[];
    summary?: { written?: number; exists?: number; failed?: number };
  }>("/api/metadata/editor/metadata-files", {
    method: "POST",
    body: { library: libraryId, ids, sidecar: true, embed: options.embed, overwrite: options.overwrite },
  });
  const results = (raw.results ?? []).map((entry): MetadataFileResult => ({
    id: entry.id ?? "",
    title: entry.title ?? "",
    status: entry.status === "written" || entry.status === "exists" ? entry.status : "failed",
    sidecar: entry.sidecar ?? "",
    message: entry.message ?? "",
  }));
  return {
    results,
    summary: {
      written: raw.summary?.written ?? results.filter((entry) => entry.status === "written").length,
      exists: raw.summary?.exists ?? results.filter((entry) => entry.status === "exists").length,
      failed: raw.summary?.failed ?? results.filter((entry) => entry.status === "failed").length,
    },
  };
}

/** Count of pending field edits, for the save bar. */
export function changeCount(changes: EditorChanges): number {
  return Object.values(changes).reduce((total, fields) => total + Object.keys(fields).length, 0);
}

/** Set one field on many books at once — Calibre's bulk edit. Returns a new map; the caller keeps it in state. */
export function setOnBooks(changes: EditorChanges, books: string[], field: EditorField, value: string): EditorChanges {
  const next: EditorChanges = { ...changes };
  for (const book of books) next[book] = { ...(next[book] ?? {}), [field]: value };
  return next;
}

export interface EditorAll {
  items: EditorBook[];
  total: number;
  libraryTotal: number;
  counts: Record<string, number>;
  columns: { name: string; label: string }[];
  transferTo: TransferTarget[];
}

/**
 * Loads every matching row so the whole library is one scrollable spreadsheet instead of pages.
 *
 * It asks for all of them in **one** request first. Every request to this endpoint builds, filters and sorts every
 * row of the library before slicing — so chunking meant the server did identical work once per chunk: measured on the
 * 5 544-book `test` library, six chunks of 36 ms (216 ms) to deliver 4 068 kB that one 91 ms request returns. The
 * server caps a one-shot response
 * at its payload limit and reports the real `total`, so a library past that limit falls back to exactly the chunked
 * walk this always did (it compares what it received against the total it was told).
 */
export async function fetchAllEditorBooks(
  query: Omit<EditorQuery, "offset" | "limit">,
  signal?: AbortSignal,
): Promise<EditorAll> {
  const CHUNK = 1000;
  const items: EditorBook[] = [];
  let page = await fetchEditorBooks({ ...query, offset: 0, limit: "all" }, signal);
  items.push(...page.items);
  while (items.length < page.total && page.items.length > 0) {
    const next = await fetchEditorBooks({ ...query, offset: items.length, limit: CHUNK }, signal);
    // A short page is the server saying there is nothing more, whatever the total said. Without this the loop asked
    // for the same empty window for ever when the total over-reported or was missing.
    if (next.items.length === 0) break;
    items.push(...next.items);
    page = next;
  }
  const last = page;
  // Every page carries the same totals, counts and column definitions; read them from the final one.
  const summary = last as NonNullable<typeof last>;
  return {
    items,
    total: summary.total,
    libraryTotal: summary.libraryTotal,
    counts: summary.counts,
    columns: summary.columns,
    transferTo: summary.transferTo,
  };
}

/** Per-field validation, the same rules the server enforces (internal/web/library_editor_sort.go's editorFieldProblem,
 *  plus the title/series checks from library_editor.go). Rating is accepted here even though the bulk picker does not
 *  offer it yet; the server already validates it and a future field must not skip the check. */
export function validateField(field: EditorField | "rating", value: string): string | undefined {
  const text = value.trim();
  if (field === "title" && text === "") return "A title cannot be empty.";
  if (field === "series_index" && text !== "") {
    const number = Number(text);
    if (!Number.isFinite(number) || number <= 0) return "A volume number must be a positive number.";
  }
  if (field === "rating" && text !== "") {
    const stars = Number(text);
    if (!Number.isFinite(stars) || stars < 0 || stars > 5) return "A rating is between 0 and 5 stars.";
  }
  if (field === "identifiers" && text !== "") {
    for (const part of text.split(",")) {
      const trimmed = part.trim();
      const colon = trimmed.indexOf(":");
      if (colon === -1) return "Identifiers look like isbn:978…, hardcover:dune (separate several with commas).";
      const scheme = trimmed.slice(0, colon);
      const id = trimmed.slice(colon + 1);
      if (scheme.trim() === "" || id.trim() === "" || /[ <>&"'/]/.test(scheme)) {
        return "Identifiers look like isbn:978…, hardcover:dune (separate several with commas).";
      }
    }
  }
  return undefined;
}

/** Set one field on many books. Values are trimmed, the way the legacy editor did it. */
export function setAllOn(books: EditorBook[], field: EditorField, value: string): EditorChanges {
  const next: EditorChanges = {};
  for (const book of books) next[book.id] = { [field]: value.trim() };
  return next;
}

/** Give the books, in the order given, the numbers start, start+step, … */
export function renumberBooks(books: EditorBook[], start = 1, step = 1): EditorChanges {
  const clean = (number: number) => String(Math.round(number * 1000) / 1000);
  const next: EditorChanges = {};
  books.forEach((book, index) => {
    next[book.id] = { series_index: clean(start + index * step) };
  });
  return next;
}

/** Swap text inside a field. With `prefixOnly` only text at the start is touched — what stripping "Series - " needs. */
export function replaceInBooks(
  books: EditorBook[],
  field: EditorField,
  find: string,
  replacement: string,
  { prefixOnly = false, matchCase = false }: { prefixOnly?: boolean; matchCase?: boolean } = {},
): EditorChanges {
  if (find === "") return {};
  const escaped = find.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const pattern = new RegExp(prefixOnly ? `^${escaped}` : escaped, prefixOnly ? (matchCase ? "" : "i") : matchCase ? "g" : "gi");
  const next: EditorChanges = {};
  for (const book of books) {
    const before = valueOf(book, field);
    const after = before.replace(pattern, () => replacement).replace(/\s{2,}/g, " ").trim();
    if (after !== before) next[book.id] = { [field]: after };
  }
  return next;
}

/** Merge freshly computed changes over the pending ones, per book and per field. */
export function mergeChanges(base: EditorChanges, incoming: EditorChanges): EditorChanges {
  const next: EditorChanges = { ...base };
  for (const [book, fields] of Object.entries(incoming)) {
    next[book] = { ...(next[book] ?? {}), ...fields };
  }
  return next;
}

/** Which tool staged one field of one book. The review panel labels a change with it ("From Find ISBNs"), and a task's
 *  review is exactly the subset whose fields came from that tool — which is how two tools' results can be reviewed and
 *  applied independently without a second staging map. */
export interface FieldSource {
  tool: string;
  /** The tool's own name, as the tasks endpoint sends it, so a label cannot drift from the row it came from. */
  title: string;
}

export type EditorSources = Record<string, Partial<Record<EditorField, FieldSource>>>;

/** Tag every field in `incoming` with the tool that proposed it. */
export function tagChanges(sources: EditorSources, incoming: EditorChanges, source: FieldSource): EditorSources {
  const next: EditorSources = { ...sources };
  for (const [book, fields] of Object.entries(incoming)) {
    const forBook = { ...(next[book] ?? {}) };
    for (const field of Object.keys(fields) as EditorField[]) forBook[field] = source;
    next[book] = forBook;
  }
  return next;
}

/** The staged changes one tool put there, and nothing else. */
export function changesFrom(changes: EditorChanges, sources: EditorSources, tool: string): EditorChanges {
  const next: EditorChanges = {};
  for (const [book, fields] of Object.entries(changes)) {
    for (const field of Object.keys(fields) as EditorField[]) {
      if (sources[book]?.[field]?.tool !== tool) continue;
      next[book] = { ...(next[book] ?? {}), [field]: fields[field] };
    }
  }
  return next;
}

/** Drop exactly the fields that were just written, so another tool's staged work survives a save. */
export function withoutChanges(changes: EditorChanges, applied: EditorChanges): EditorChanges {
  const next: EditorChanges = { ...changes };
  for (const [book, fields] of Object.entries(applied)) {
    const forBook = { ...(next[book] ?? {}) };
    for (const field of Object.keys(fields) as EditorField[]) delete forBook[field];
    if (Object.keys(forBook).length === 0) delete next[book];
    else next[book] = forBook;
  }
  return next;
}

/** The same, for the tags: a field that is no longer staged cannot keep claiming a tool. */
export function withoutSources(sources: EditorSources, applied: EditorChanges): EditorSources {
  const next: EditorSources = { ...sources };
  for (const [book, fields] of Object.entries(applied)) {
    const forBook = { ...(next[book] ?? {}) };
    for (const field of Object.keys(fields) as EditorField[]) delete forBook[field];
    if (Object.keys(forBook).length === 0) delete next[book];
    else next[book] = forBook;
  }
  return next;
}

/** "isbn:123, hardcover:abc" with one scheme replaced or added; the other identifiers survive. */
export function identifierWith(existing: string, scheme: string, value: string): string {
  const parts = existing
    .split(",")
    .map((part) => part.trim())
    .filter((part) => part !== "")
    .filter((part) => !part.toLowerCase().startsWith(`${scheme.toLowerCase()}:`));
  if (value !== "") parts.push(`${scheme}:${value}`);
  return parts.join(", ");
}

/** Does the book already carry an ISBN in its identifiers? */
export function isbnOf(book: EditorBook): string {
  for (const part of book.identifiers.split(",")) {
    const [scheme, value] = part.split(":");
    if (scheme !== undefined && scheme.trim().toLowerCase() === "isbn" && (value ?? "").trim() !== "") return (value ?? "").trim();
  }
  return "";
}

/** What taking a certain match does to one book: fill the fields it has nothing in, and add the link. Never replaces a
 *  value the book already says — that is the difference between "Use matches" and rewriting metadata. */
/**
 * A blurb without the recap marker the publisher leaves at its front.
 *
 * Proposals sometimes arrive as "(Volume 6)Accelerator has killed thousands of Sisters…" on the volume 7 record: the text
 * itself is the right book's, but it opens by naming the volume it follows, which reads as a mismatch on a row that says
 * "Volume 07". The marker is stripped only when it names a volume other than this book's own, so a blurb that really is
 * about its own volume keeps whatever it says.
 */
function blurbFor(book: EditorBook, overview: string): string {
  const marker = /^\s*\(?\s*(?:volume|vol\.?|tome|book)\s*0*(\d+(?:\.\d+)?)\s*\)?\s*[:.\u2014-]?\s*/i.exec(overview);
  if (marker === null) return overview;
  const named = Number(marker[1]);
  const own = book.seriesIndex;
  if (own !== undefined && Number.isFinite(own) && Math.abs(named - own) < 0.01) return overview;
  const rest = overview.slice(marker[0].length).trim();
  // Only when something is left: a blurb that is nothing but the marker is not ours to empty.
  return rest === "" ? overview : rest;
}

export function matchFill(book: EditorBook, editable: readonly EditorField[]): Partial<Record<EditorField, string>> {
  const match = book.match;
  if (match === undefined || !book.matchClear) return {};
  const fields: Partial<Record<EditorField, string>> = {};
  const take = (field: EditorField, from: string, to: string) => {
    if (!editable.includes(field)) return;
    if (to !== "" && to !== from && from === "") fields[field] = to;
  };
  take("title", book.title, match.title);
  take("authors", book.authors.join(" & "), match.authors.join(" & "));
  take("published", yearOf(book.published), match.year > 0 ? String(match.year) : "");
  take("description", book.description, match.overview === "" ? "" : blurbFor(book, match.overview));
  if (editable.includes("identifiers") && match.providerId !== "" && /hardcover/i.test(match.provider)) {
    const identifiers = identifierWith(book.identifiers, "hardcover", match.providerId);
    if (identifiers !== book.identifiers) fields.identifiers = identifiers;
  }
  return fields;
}

/** Bulk "Use clear matches": every book with a certain match, as pending edits. */
export function matchFills(books: EditorBook[], editable: readonly EditorField[]): EditorChanges {
  const next: EditorChanges = {};
  for (const book of books) {
    const fields = matchFill(book, editable);
    if (Object.keys(fields).length > 0) next[book.id] = fields;
  }
  return next;
}

/** A title, a name or a series as a person compares them: case, spacing, accents and punctuation are not the
 *  difference anyone is looking for. "Dune: Messiah" and "Dune Messiah" are the same book, and rewriting one into the
 *  other would bury the changes that matter under a page of cosmetic ones. */
function sameText(left: string, right: string): boolean {
  const shape = (value: string) =>
    value
      .normalize("NFKD")
      .replace(/[\u0300-\u036f]/g, "")
      .toLowerCase()
      .replace(/[^\p{L}\p{N}]+/gu, "");
  return shape(left) === shape(right);
}

/**
 * What "Replace from the match" rewrites: every field the match owns and disagrees about.
 *
 * The point is the case the fill mode cannot touch — "The Last Wish (Polish)" is not empty, so filling never fixes it,
 * and a series spelled "Wiedźmin" next to Hardcover's "The Witcher" stays wrong forever.
 *
 * Names (title, authors, series, series position) are compared loosely, because "Dune: Messiah" and "Dune Messiah" are
 * the same name and rewriting one into the other is noise. The year and the blurb are compared exactly: a different
 * year is a different year, and a blurb is prose, so punctuation is not a cosmetic difference inside it.
 *
 * The hardcover link is written here too. A wrong or missing hardcover id is the one identifier a match can correct,
 * and it is what every later refresh greps for; the ISBN is left alone, because a match never tells you an ISBN.
 *
 * It never blanks a field. A match that does not know the series says nothing about the one the book already has.
 */
export function matchReplace(book: EditorBook, editable: readonly EditorField[]): Partial<Record<EditorField, string>> {
  const match = book.match;
  if (match === undefined || !book.matchClear) return {};
  const fields: Partial<Record<EditorField, string>> = {};
  const take = (field: EditorField, from: string, to: string, compare: (a: string, b: string) => boolean = sameText) => {
    if (!editable.includes(field)) return;
    const wanted = to.trim();
    if (wanted === "" || compare(from.trim(), wanted)) return;
    fields[field] = wanted;
  };
  const exact = (left: string, right: string) => left === right;
  take("title", book.title, match.title);
  take("authors", book.authors.join(" & "), match.authors.join(" & "));
  take("series", book.series, match.series);
  take("published", yearOf(book.published), match.year > 0 ? String(match.year) : "", exact);
  take("description", book.description, match.overview, exact);
  // 0 is Hardcover's "not placed in this series", and the server reads series_index as a number: writing it would make
  // the book the zeroth of its series. Undefined means the provider said nothing, not that the book has no position.
  const index = match.seriesIndex;
  if (editable.includes("series_index") && index !== undefined && index > 0 && index !== book.seriesIndex) {
    fields.series_index = String(index);
  }
  // The identifier list is a whole string: the link is merged in so an existing isbn: (or amazon:) survives.
  if (editable.includes("identifiers") && match.providerId !== "" && /hardcover/i.test(match.provider)) {
    const identifiers = identifierWith(book.identifiers, "hardcover", match.providerId);
    if (identifiers !== book.identifiers) fields.identifiers = identifiers;
  }
  return fields;
}

/** One search on Hardcover for one book, with whatever words the person chose. */
export interface CandidateSearch {
  /** The words the server actually searched with (it retries without the author when that finds nothing). */
  title: string;
  authors: string[];
  candidates: EditorMatch[];
  /** One candidate is well ahead of the rest. */
  clear: boolean;
}

/**
 * Search Hardcover again for one book, with words the person can change.
 *
 * The bulk lookup searches once, with the book's own title — and a title like "-EIGHTY-SIX - Volume 07" finds
 * "Lovelace, Volume 07" at 16%, which is worse than nothing because it looks like an answer. Being able to say
 * "86 EIGHTY SIX Vol 7 Mist" and see the ranked list is the difference between a wrong match and a right one.
 */
export async function searchMatches(
  libraryId: string,
  bookId: string,
  query: { title?: string; author?: string } = {},
): Promise<CandidateSearch> {
  const params = new URLSearchParams({ library: libraryId, book: bookId });
  if (query.title !== undefined && query.title !== "") params.set("title", query.title);
  if (query.author !== undefined && query.author !== "") params.set("author", query.author);
  const raw = await request<{
    title?: string;
    authors?: string[] | null;
    clear?: boolean;
    candidates?: {
      title?: string;
      authors?: string[] | null;
      year?: number | null;
      series?: string | null;
      series_index?: number | null;
      overview?: string | null;
      provider?: string | null;
      provider_id?: string | null;
      score?: number | null;
    }[] | null;
  }>(`/api/metadata/editor/match?${params}`);
  return {
    title: raw.title ?? "",
    authors: raw.authors ?? [],
    clear: raw.clear === true,
    candidates: (raw.candidates ?? []).map((entry) => ({
      title: entry.title ?? "",
      authors: entry.authors ?? [],
      year: entry.year ?? 0,
      series: entry.series ?? "",
      seriesIndex: entry.series_index ?? undefined,
      overview: entry.overview ?? "",
      provider: entry.provider ?? "",
      providerId: entry.provider_id ?? "",
      score: entry.score ?? 0,
    })),
  };
}

/** Bulk "Replace from the match": every book with a certain match the match disagrees with, as pending edits. */
export function matchReplaces(books: EditorBook[], editable: readonly EditorField[]): EditorChanges {
  const next: EditorChanges = {};
  for (const book of books) {
    const fields = matchReplace(book, editable);
    if (Object.keys(fields).length > 0) next[book.id] = fields;
  }
  return next;
}

/**
 * How the ISBN read from the file compares with the one the book already carries:
 * `missing` — the book has none, and the file offers one (the only case the bulk fill acts on);
 * `same` — the file agrees with the metadata; `differs` — it does not, which is what a wrong or duplicated ISBN
 * looks like and the reason the search can be asked to recheck books that already have one.
 */
export function isbnState(book: EditorBook): "none" | "missing" | "same" | "differs" {
  const found = (book.isbnFound ?? "").trim();
  if (found === "") return "none";
  const current = isbnOf(book);
  if (current === "") return "missing";
  const digits = (value: string) => value.toLowerCase().replace(/[^0-9x]/g, "");
  return digits(found) === digits(current) ? "same" : "differs";
}

/** Bulk "Use found ISBNs": only books that have none and were given one by the Find ISBNs job. */
export function isbnFills(books: EditorBook[], editable: readonly EditorField[]): EditorChanges {
  if (!editable.includes("identifiers")) return {};
  const next: EditorChanges = {};
  for (const book of books) {
    if (book.isbnFound === "" || isbnOf(book) !== "") continue;
    next[book.id] = { identifiers: identifierWith(book.identifiers, "isbn", book.isbnFound) };
  }
  return next;
}

// ---- collections ----
export interface EditorCollection {
  id: string;
  name: string;
  /** A smart collection is a saved rule; its members are worked out, not picked. */
  smart: boolean;
  count: number;
}

const collectionSchema = z.looseObject({
  id: z.optional(z.string()),
  name: z.optional(z.string()),
  smart: z.optional(z.nullable(z.boolean())),
  count: z.optional(z.nullable(z.number())),
});

export async function fetchCollections(libraryId: string): Promise<EditorCollection[]> {
  const raw = await request<{ collections?: unknown }>(
    `/api/metadata/editor/collections?library=${encodeURIComponent(libraryId)}`,
  );
  return z
    .array(collectionSchema)
    .parse(raw.collections ?? [])
    .map((entry) => ({ id: entry.id ?? "", name: entry.name ?? "", smart: entry.smart === true, count: entry.count ?? 0 }))
    .filter((entry) => entry.id !== "");
}

/** Put books in a collection, or take them out. Passing a name with no id creates the collection. */
export async function setCollectionMembers(
  libraryId: string,
  target: { id?: string; name?: string },
  ids: string[],
  remove: boolean,
): Promise<void> {
  await request<unknown>("/api/metadata/editor/collections", {
    method: "POST",
    body: { library: libraryId, collection: target.id ?? "", name: target.name ?? "", ids, remove },
  });
}

// ---- move or copy to another library ----
export interface TransferPreview {
  ready: number;
  blocked: number;
  to: string;
  books: { id: string; title: string; reason: string }[];
}

export async function previewTransfer(
  libraryId: string,
  to: string,
  ids: string[],
  mode: "move" | "copy",
): Promise<TransferPreview> {
  const raw = await request<unknown>("/api/metadata/editor/transfer", {
    method: "POST",
    body: { library: libraryId, to, ids, mode, preview: true },
  });
  const parsed = z
    .looseObject({
      ready: z.optional(z.number()),
      blocked: z.optional(z.number()),
      to: z.optional(z.string()),
      books: z.optional(
        z.nullable(
          z.array(
            z.looseObject({ id: z.optional(z.string()), title: z.optional(z.string()), reason: z.optional(z.string()) }),
          ),
        ),
      ),
    })
    .parse(raw);
  return {
    ready: parsed.ready ?? 0,
    blocked: parsed.blocked ?? 0,
    to: parsed.to ?? "",
    books: (parsed.books ?? []).map((book) => ({ id: book.id ?? "", title: book.title ?? "", reason: book.reason ?? "" })),
  };
}

export async function applyTransfer(
  libraryId: string,
  to: string,
  ids: string[],
  mode: "move" | "copy",
): Promise<{ token: string; rescan: string[] }> {
  const raw = await request<{ token?: string; rescan?: string[] }>("/api/metadata/editor/transfer", {
    method: "POST",
    body: { library: libraryId, to, ids, mode, preview: false },
  });
  return { token: raw.token ?? "", rescan: raw.rescan ?? [] };
}

// ---- background jobs (Find ISBNs, Find matches, the AI asks) ----
export type EditorTool = "isbn" | "isbn-ask" | "matches" | "match-ask" | "check" | "count";

export interface JobState {
  status: "idle" | "queued" | "running" | "ready" | "failed" | "canceled";
  current: number;
  total: number;
  message: string;
  error: string;
}

const jobSchema = z.looseObject({
  status: z.optional(z.string()),
  current: z.optional(z.nullable(z.number())),
  total: z.optional(z.nullable(z.number())),
  message: z.optional(z.nullable(z.string())),
  error: z.optional(z.nullable(z.string())),
});

function jobPath(tool: EditorTool): string {
  return `/api/metadata/editor/${tool}`;
}

/** Start a job on the selection (ids) or the whole library (no ids). It keeps running if this page closes. */
export async function startJob(
  libraryId: string,
  tool: EditorTool,
  ids: string[],
  options?: { recheck?: boolean },
): Promise<void> {
  await request<unknown>(jobPath(tool), {
    method: "POST",
    body: { library: libraryId, ids, ...(options?.recheck === true ? { recheck: true } : {}) },
  });
}

export async function jobState(libraryId: string, tool: EditorTool): Promise<JobState> {
  const raw = jobSchema.parse(await request<unknown>(`${jobPath(tool)}?library=${encodeURIComponent(libraryId)}`));
  const status = raw.status ?? "idle";
  return {
    status: (["idle", "queued", "running", "ready", "failed", "canceled"].includes(status) ? status : "idle") as JobState["status"],
    current: raw.current ?? 0,
    total: raw.total ?? 0,
    message: raw.message ?? "",
    error: raw.error ?? "",
  };
}

export async function stopJob(libraryId: string, tool: EditorTool): Promise<void> {
  await request<unknown>(`${jobPath(tool)}?library=${encodeURIComponent(libraryId)}`, { method: "DELETE" });
}

// ---- tasks (one row per tool run, see docs/editor-tasks-plan.md) ----
//
// Each tool owns its results and its own dismissal set, so what one tool's run found can be put aside without hiding
// the same books from another tool. The server is the truth: `found` and `dismissed` are what the row reports, and
// `dismissedBooks` is the exclusion list every browser uses when staging that task.
export interface EditorTask {
  /** The server's id for the tool: "isbn", "match", "tidy", …. Used verbatim in the dismiss path. */
  tool: string;
  /** The tool's name, from the server, so a row never invents a wording the run does not use. */
  title: string;
  state: "idle" | "running" | "finished";
  found: number;
  dismissed: number;
  /** Book ids the server holds as dismissed for this tool. The panel unions these with any optimistic local ids. */
  dismissedBooks: string[];
  /** When it last ran, ISO; "" for a tool that never has. */
  ranAt: string;
}

/** The tools whose rows can start a run from the panel, mapped to the job the Tools row already starts. A tool that
 *  is a read (the cleanup rules) is not here: re-running it would be a different action, not a job. */
export const TASK_JOBS: Record<string, EditorTool> = { isbn: "isbn", match: "matches" };

const taskSchema = z.looseObject({
  tool: z.optional(z.string()),
  title: z.optional(z.string()),
  state: z.optional(z.string()),
  found: z.optional(z.nullable(z.number())),
  dismissed: z.optional(z.nullable(z.number())),
  dismissed_books: z.optional(z.nullable(z.array(z.string()))),
  ran_at: z.optional(z.nullable(z.string())),
});

export async function fetchEditorTasks(libraryId: string, signal?: AbortSignal): Promise<EditorTask[]> {
  const raw = await request<{ tasks?: unknown }>(
    `/api/metadata/editor/tasks?library=${encodeURIComponent(libraryId)}`,
    signal === undefined ? {} : { signal },
  );
  return z
    .array(taskSchema)
    .parse(raw.tasks ?? [])
    .filter((task) => (task.tool ?? "") !== "")
    .map((task) => {
      const state = task.state ?? "idle";
      return {
        tool: task.tool ?? "",
        title: task.title ?? task.tool ?? "",
        state: (["idle", "running", "finished"].includes(state) ? state : "idle") as EditorTask["state"],
        found: task.found ?? 0,
        dismissed: task.dismissed ?? 0,
        dismissedBooks: task.dismissed_books ?? [],
        ranAt: task.ran_at ?? "",
      };
    });
}

/** Put books aside for one tool. No books means "everything it found" — the server reads an empty list that way, so
 *  the panel does not have to enumerate a 251-row title run to say "none of these". */
export async function dismissTask(libraryId: string, tool: string, books: string[] = []): Promise<void> {
  await request<unknown>(`/api/metadata/editor/tasks/${encodeURIComponent(tool)}/dismiss`, {
    method: "POST",
    body: { library: libraryId, books },
  });
}

/** Bring back everything one tool had put aside. Only that tool: the other rows keep their own answers. */
export async function restoreTask(libraryId: string, tool: string): Promise<void> {
  await request<unknown>(`/api/metadata/editor/tasks/${encodeURIComponent(tool)}/dismiss?library=${encodeURIComponent(libraryId)}`, {
    method: "DELETE",
  });
}

/** Which fields a Hardcover match may write for one library. The server keeps this per library, so it travels
 *  with the library rather than with the browser that chose it.
 *
 *  The endpoint answers the seven names when nothing has been saved; it is not the client's job to invent that
 *  default, and a client that did would disagree with a second browser the moment someone saved a narrower list. */
export async function fetchMatchFields(libraryId: string, signal?: AbortSignal): Promise<string[]> {
  const raw = await request<{ fields?: unknown }>(
    `/api/metadata/editor/match-fields?library=${encodeURIComponent(libraryId)}`,
    signal === undefined ? {} : { signal },
  );
  // Loose, like the neighbours here: the names are checked by the server on the way in, and the editor narrows
  // the answer to the fields it can actually write (matchFields.ts's MATCH_WRITABLE) rather than trusting it.
  return z.array(z.string()).parse(raw.fields ?? []);
}

/** Replace one library's list of writable match fields. An empty list is a real choice — a match writes nothing —
 *  so it is sent as `[]` and never turned into all seven on the way out. */
export async function saveMatchFields(libraryId: string, fields: readonly string[]): Promise<void> {
  await request<unknown>("/api/metadata/editor/match-fields", {
    method: "PUT",
    body: { library: libraryId, fields },
  });
}

/** Which rows to draw for a box scrolled `scrollTop` pixels down and `viewport` pixels tall, plus blank space above and
 *  below them. Ported from the legacy editor's virtual-rows.js so a 20 000-row library scrolls like a desktop app. */
export function windowFor({
  scrollTop,
  viewport,
  rowHeight,
  count,
  overscan = 12,
}: {
  scrollTop: number;
  viewport: number;
  rowHeight: number;
  count: number;
  overscan?: number;
}): { start: number; end: number; before: number; after: number } {
  const height = Math.max(1, rowHeight);
  const start = Math.max(0, Math.floor(Math.max(0, scrollTop) / height) - overscan);
  const end = Math.min(count, Math.ceil((Math.max(0, scrollTop) + viewport) / height) + overscan);
  return { start, end: Math.max(start, end), before: start * height, after: Math.max(0, (count - Math.max(start, end)) * height) };
}
