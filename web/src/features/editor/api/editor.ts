// features/editor/api/editor.ts — the library editor's metadata table.
//
// The server side already exists and is the same API the legacy editor used (internal/web/library_editor.go):
//
//   GET  /api/metadata/editor/books?library=&offset=&limit=  → { items[], total, library_total, columns[], … }
//   POST /api/metadata/editor/edit   { library, changes: {bookId: {field: value}}, preview: true|false }
//        preview → { changes: [{book, title, field, from, to}] }   (nothing written)
//        apply   → { changed, undo }                               (undo token)
//   POST /api/metadata/editor/undo   { library, undo }
//
// Two things about that contract shape this file. Edits are addressed by book id and field name, not by row, so one
// save can carry changes across many books; and the apply call takes a *preview* pass first, which is how the legacy
// editor showed a from→to list before touching a single file. Both are preserved here rather than simplified away —
// an editor that writes metadata needs a "show me what this does" step.
import { z } from "zod";
import { request } from "../../../lib/http";

export interface EditorBook {
  id: string;
  title: string;
  authors: string[];
  series: string;
  seriesIndex: number | undefined;
  format: string;
  publisher: string;
  published: string;
  language: string;
  rating: number;
  identifiers: string;
  path: string;
  edited: boolean;
  issues: string[];
}

const bookSchema = z.looseObject({
  id: z.string(),
  title: z.string().optional(),
  authors: z.array(z.string()).nullable().optional(),
  series: z.string().optional(),
  series_index: z.number().nullable().optional(),
  format: z.string().optional(),
  publisher: z.string().optional(),
  published: z.string().optional(),
  language: z.string().optional(),
  rating: z.number().optional(),
  identifiers: z.string().optional(),
  path: z.string().optional(),
  edited: z.boolean().optional(),
  issues: z.array(z.string()).nullable().optional(),
});

const booksSchema = z.looseObject({
  items: z.array(bookSchema).nullable().optional(),
  total: z.number().optional(),
  library_total: z.number().optional(),
});

/** Fields Calibre owns. Writing them from Mochil is refused with a 409 (internal/web/library_editor.go's
 *  `calibreOwnedFields`) because Calibre would overwrite them on its next save — so the table must not offer them. */
export const CALIBRE_OWNED_FIELDS: readonly EditorField[] = ["title", "authors", "series", "series_index", "identifiers"];

/** Which of a library's fields this editor may write. A Calibre library keeps its own metadata. */
export function editableFieldsFor(sourceType: string): readonly EditorField[] {
  return sourceType === "calibre" ? EDITOR_FIELDS.filter((field) => !CALIBRE_OWNED_FIELDS.includes(field)) : EDITOR_FIELDS;
}

export interface EditorPage {
  items: EditorBook[];
  total: number;
}

/** The fields the table lets you edit. Deliberately the same names the server validates; anything else is rejected. */
export const EDITOR_FIELDS = [
  "title",
  "authors",
  "series",
  "series_index",
  "publisher",
  "published",
  "language",
  "identifiers",
] as const;

export type EditorField = (typeof EDITOR_FIELDS)[number];

/** A book's editable value for one field, in the form the field displays and round-trips (authors joined with " & "). */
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
      return book.published;
    case "language":
      return book.language;
    case "identifiers":
      return book.identifiers;
  }
}

export async function fetchEditorBooks(libraryId: string, offset: number, limit: number): Promise<EditorPage> {
  const params = new URLSearchParams({ library: libraryId, offset: String(offset), limit: String(limit) });
  const raw = await request<unknown>(`/api/metadata/editor/books?${params}`);
  const parsed = booksSchema.parse(raw);
  return {
    total: parsed.total ?? parsed.library_total ?? 0,
    items: (parsed.items ?? []).map((book): EditorBook => ({
      id: book.id,
      title: book.title ?? "",
      authors: book.authors ?? [],
      series: book.series ?? "",
      seriesIndex: book.series_index ?? undefined,
      format: book.format ?? "",
      publisher: book.publisher ?? "",
      published: book.published ?? "",
      language: book.language ?? "",
      rating: book.rating ?? 0,
      identifiers: book.identifiers ?? "",
      path: book.path ?? "",
      edited: book.edited === true,
      issues: book.issues ?? [],
    })),
  };
}

/** `changes` is keyed by book id, then field name — exactly what the server expects. */
export type EditorChanges = Record<string, Partial<Record<EditorField, string>>>;

export interface EditorChange {
  book: string;
  title: string;
  field: string;
  from: string;
  to: string;
}

const changeSchema = z.looseObject({
  book: z.string().optional(),
  title: z.string().optional(),
  field: z.string().optional(),
  from: z.string().optional(),
  to: z.string().optional(),
});

/** What applying the pending changes would do, without doing it. */
export async function previewChanges(libraryId: string, changes: EditorChanges): Promise<EditorChange[]> {
  const raw = await request<{ changes?: unknown }>("/api/metadata/editor/edit", {
    method: "POST",
    body: { library: libraryId, changes, preview: true },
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

export async function applyChanges(libraryId: string, changes: EditorChanges): Promise<ApplyResult> {
  const raw = await request<{ changed?: number; undo?: string }>("/api/metadata/editor/edit", {
    method: "POST",
    body: { library: libraryId, changes, preview: false },
  });
  return { changed: raw.changed ?? 0, undo: raw.undo ?? "" };
}

export async function undoChanges(libraryId: string, token: string): Promise<void> {
  await request<unknown>("/api/metadata/editor/undo", { method: "POST", body: { library: libraryId, undo: token } });
}

/** Count of pending field edits, for the save bar. */
export function changeCount(changes: EditorChanges): number {
  return Object.values(changes).reduce((total, fields) => total + Object.keys(fields).length, 0);
}
