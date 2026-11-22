// features/notes/api.ts — the wiki half of Notes (plan docs/rewrite-progress.md §2.7). `/api/wiki` is a real,
// already-shipped CRUD API (internal/web/wiki_http.go) with folders, pages, trash/restore/purge, history and
// backlinks — this slice uses folders + page CRUD only; trash/restore/purge/history/backlinks are a real,
// documented gap (see NotesScreen.tsx's own header comment), and so is everything "vault"/"documents" (a
// different, read-only library kind with its own `/api/documents` — a Library-screen concern, not an editor one).
//
// One real wrinkle ported from the server, not invented: wiki errors come back as a **plain-text** body
// (`http.Error`, not the rest of the app's `{"error": "..."}` JSON), including the exact save-conflict message
// ("...has changed since you loaded it" style, from internal/wiki's ErrConflict). `lib/http`'s `HttpError`
// already reads the body as plain text for non-JSON error responses (confirmed in its own source), so no special
// handling is needed here beyond catching `HttpError` and showing `.message`.
//
// Another real wrinkle, confirmed live rather than guessed: `GET /api/wiki` (the list) answers with every page's
// `content` stripped to `""` (`internal/wiki/query.go`'s `List()` does this on purpose, clearing the field before
// returning — presumably so a wiki of many pages doesn't ship every page's full body just to render a list).
// Opening a page for editing has to re-fetch it by id (`getPage`) rather than trusting the list item's content.
import { request } from "../../../lib/http";

export interface WikiPage {
  id: string;
  title: string;
  folder?: string | undefined;
  content: string;
  revision: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string | undefined;
}

export async function listFolders(): Promise<string[]> {
  return request<string[]>("/api/wiki/folders");
}

export async function listPages(): Promise<WikiPage[]> {
  return request<WikiPage[]>("/api/wiki");
}

export async function getPage(id: string): Promise<WikiPage> {
  return request<WikiPage>(`/api/wiki/${encodeURIComponent(id)}`);
}

export async function createPage(title: string, folder: string, content: string): Promise<WikiPage> {
  return request<WikiPage>("/api/wiki", { method: "POST", body: { title, folder, content } });
}

export async function updatePage(
  id: string,
  title: string,
  folder: string,
  content: string,
  expectedRevision: number,
): Promise<WikiPage> {
  return request<WikiPage>(`/api/wiki/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: { title, folder, content, expected_revision: expectedRevision },
  });
}

export async function deletePage(id: string, expectedRevision: number): Promise<void> {
  await request<WikiPage>(`/api/wiki/${encodeURIComponent(id)}?expected_revision=${expectedRevision}`, {
    method: "DELETE",
  });
}

export async function createFolder(folder: string): Promise<string> {
  const result = await request<{ folder: string }>("/api/wiki/folders", { method: "POST", body: { folder } });
  return result.folder;
}
