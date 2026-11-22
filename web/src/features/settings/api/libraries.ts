// features/settings/api/libraries.ts — configuring libraries: the config entries inside the settings document, the
// folder browser that picks a path, and the manual scan.
//
// What the server actually does on save matters for how this is written. `PUT /api/settings` is a *live* apply
// (cmd/mochil/live.go's `apply`): the new config is written to a pending file, changed libraries are opened and
// scanned, the handler is swapped, and the response reports what happened. Adding a library therefore takes effect
// immediately — no restart, no "scan later" step. That is why the panel reports `libraries_scanned` instead of
// telling the reader to go and press something else.
//
// Existing library objects are never rebuilt: adding appends a new object and removing filters one out, so every
// field this app has never heard of (preferred formats, per-library scan interval, calibre options, vault writes)
// survives untouched. Only the object this app *creates* is written from scratch, and it is written with the same
// field set the Go struct marshals (internal/appconfig/config.go's `Library`), including empty strings for the
// source fields a filesystem library doesn't use.
import { fetchSettings, putSettings, type SettingsApplyResult, type SettingsDocument } from "./settings";
import { request } from "../../../lib/http";

export type LibraryKind =
  | "books"
  | "comics"
  | "manga"
  | "mixed"
  | "movies"
  | "tv"
  | "anime"
  | "audiobooks"
  | "podcasts"
  | "music"
  | "documents"
  | "vault";

/** The server's own accepted values (appconfig's validation): anything else is rejected on save. */
export const LIBRARY_KINDS: { id: LibraryKind; label: string }[] = [
  { id: "books", label: "Books" },
  { id: "comics", label: "Comics" },
  { id: "manga", label: "Manga" },
  { id: "mixed", label: "Mixed" },
  { id: "audiobooks", label: "Audiobooks" },
  { id: "podcasts", label: "Podcasts" },
  { id: "music", label: "Music" },
  { id: "movies", label: "Movies" },
  { id: "tv", label: "TV" },
  { id: "anime", label: "Anime" },
  { id: "documents", label: "Documents" },
  { id: "vault", label: "Obsidian vault" },
];

export interface LibraryEntry {
  id: string;
  name: string;
  kind: string;
  /** `source.path` — the folder or Calibre directory this library reads. Empty for a remote source. */
  path: string;
  /** The raw object, so a caller can inspect fields this app doesn't model without a second parse. */
  raw: Record<string, unknown>;
}

/** Reads the `libraries` array defensively: a field that isn't the type expected reads as empty rather than
 *  throwing, because one malformed entry must not make the whole panel — or the whole settings document — unusable. */
export function readLibraryEntries(settings: SettingsDocument): LibraryEntry[] {
  const libraries = settings.libraries;
  if (!Array.isArray(libraries)) return [];
  const entries: LibraryEntry[] = [];
  for (const value of libraries) {
    if (typeof value !== "object" || value === null || Array.isArray(value)) continue;
    const raw = value as Record<string, unknown>;
    const source = typeof raw.source === "object" && raw.source !== null ? (raw.source as Record<string, unknown>) : {};
    entries.push({
      id: typeof raw.id === "string" ? raw.id : "",
      name: typeof raw.name === "string" ? raw.name : "",
      kind: typeof raw.kind === "string" ? raw.kind : "",
      path: typeof source.path === "string" ? source.path : "",
      raw,
    });
  }
  return entries;
}

/** A library id the server will accept: `^[a-z0-9][a-z0-9-]{0,62}$`, derived from the name and made unique. */
export function libraryIdFor(name: string, existing: string[]): string {
  const base =
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 48) || "library";
  const startsValid = /^[a-z0-9]/.test(base) ? base : `l-${base}`;
  if (!existing.includes(startsValid)) return startsValid;
  for (let suffix = 2; suffix < 1000; suffix += 1) {
    const candidate = `${startsValid}-${suffix}`;
    if (!existing.includes(candidate)) return candidate;
  }
  return `${startsValid}-${Date.now()}`;
}

export interface NewLibrary {
  name: string;
  kind: LibraryKind;
  path: string;
}

/** Adds one library and returns the server's apply report (which says how many libraries it opened and scanned). */
export async function addLibrary(input: NewLibrary): Promise<SettingsApplyResult> {
  const document = await fetchSettings();
  const existing = readLibraryEntries(document);
  const library = {
    id: libraryIdFor(input.name, existing.map((entry) => entry.id)),
    name: input.name,
    kind: input.kind,
    // Left empty on purpose: the server derives the provider from the kind (appconfig's
    // `automaticMetadataProvider` — Hardcover/Open Library for publications, TMDB for video, nothing else).
    metadata_provider: "",
    page_streaming: false,
    source: { type: "filesystem", path: input.path, url: "", repository: "", repository_name: "", root: "", manifest: "", token_file: "" },
    // "auto" lets the scanner work the layout out from the folders rather than being told.
    inference: { folder_layout: "auto", filename_author: false },
  };
  return putSettings({ ...document, libraries: [...(Array.isArray(document.libraries) ? document.libraries : []), library] });
}

/** Removes a library from the configuration. The files are not touched — only what Mochil reads changes. */
export async function removeLibrary(id: string): Promise<SettingsApplyResult> {
  const document = await fetchSettings();
  const remaining = (Array.isArray(document.libraries) ? document.libraries : []).filter((value) => {
    if (typeof value !== "object" || value === null) return true;
    return (value as Record<string, unknown>).id !== id;
  });
  return putSettings({ ...document, libraries: remaining });
}

/** Renames a library, or changes its kind, by editing its entry in the settings document in place.
 *
 *  Kind is the one field worth a warning: it decides which scanner reads the folder *and* which metadata provider
 *  the server derives (appconfig's `automaticMetadataProvider`), so changing "books" to "music" re-reads the same
 *  files a different way. Nothing is deleted — the index is rebuilt on the next scan — but the caller is expected to
 *  say so before offering the control, rather than this function guessing.
 *
 *  Every other field on the entry is preserved as-is: this is an edit, not a rewrite, and `page_streaming`,
 *  `source`, `inference` and the rest are the server's to keep. */
export async function updateLibrary(id: string, patch: { name?: string; kind?: string }): Promise<SettingsApplyResult> {
  const document = await fetchSettings();
  const libraries = Array.isArray(document.libraries) ? document.libraries : [];
  let found = false;
  const next = libraries.map((value) => {
    if (typeof value !== "object" || value === null) return value;
    const entry = value as Record<string, unknown>;
    if (entry.id !== id) return value;
    found = true;
    return { ...entry, ...(patch.name === undefined ? {} : { name: patch.name }), ...(patch.kind === undefined ? {} : { kind: patch.kind }) };
  });
  if (!found) throw new Error("That library is no longer in the configuration — reload the page.");
  return putSettings({ ...document, libraries: next });
}

/** POST /api/library-scan — rescan one library now. 202 `{job_keys, status: "queued"}`; the scan itself runs in the
 *  background, so this returns as soon as it is scheduled. */
export async function scanLibrary(libraryId: string): Promise<void> {
  await request<unknown>("/api/library-scan", { method: "POST", body: { library_id: libraryId } });
}

export interface FolderListing {
  path: string;
  parent: string | undefined;
  directories: { name: string; path: string }[];
  truncated: boolean;
}

/** GET /api/folders — the configured browsable roots, or the sub-folders of one path. */
export async function fetchFolders(path: string): Promise<FolderListing> {
  const query = path === "" ? "" : `?path=${encodeURIComponent(path)}`;
  const raw = await request<unknown>(`/api/folders${query}`);
  const listing = (typeof raw === "object" && raw !== null ? raw : {}) as Partial<FolderListing>;
  return {
    path: typeof listing.path === "string" ? listing.path : "",
    parent: typeof listing.parent === "string" ? listing.parent : undefined,
    directories: Array.isArray(listing.directories)
      ? listing.directories.filter((entry): entry is { name: string; path: string } =>
          typeof entry === "object" && entry !== null && typeof entry.name === "string" && typeof entry.path === "string",
        )
      : [],
    truncated: listing.truncated === true,
  };
}
