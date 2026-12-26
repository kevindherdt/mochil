// features/library/useLibraries.ts — the hook for the real library list, plus the two derivations that decide what a
// "shelf" is. Both live here rather than in the screens that use them, because the desktop sidebar and the library
// screen both need the same answer: a note vault is never a shelf, and a URL with no `lib` lands on the first shelf
// this build can actually browse. Two copies of that rule drift the moment a kind is added.
import { useQuery } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { fetchLibraries, type LibraryInfo } from "./api/libraries";
import { isNoteShelf, isShelvable } from "./kinds";

// Real library list changes rarely (Settings -> Libraries), so a longer staleTime is fine — unlike /api/version.
export function useLibraries(): AsyncQueryLike<LibraryInfo[]> {
  const query = useQuery({
    queryKey: ["library", "libraries"],
    queryFn: fetchLibraries,
    staleTime: 60_000,
  });
  return {
    data: query.data,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}

/** The shelves a reader can browse, in the order the server returns them. A notes vault is excluded: it has its own
 *  screen, and landing on "isn't built yet" is not a shelf. */
export function browsableShelves(libraries: LibraryInfo[] | undefined): LibraryInfo[] {
  return (libraries ?? []).filter((library) => !isNoteShelf(library.kind));
}

/** Which shelf the library screen is showing. The URL's `lib` wins whenever it is present — a row click, Back, or a
 *  shared link all set it explicitly and must beat the remembered/default shelf. Without it, the first shelf whose
 *  kind this build can render, so a fresh visit never opens on an "isn't built yet" sentence. */
export function activeShelfId(libraries: LibraryInfo[] | undefined, lib: string | undefined): string | undefined {
  if (lib !== undefined) return lib;
  const shelves = browsableShelves(libraries);
  return (shelves.find((library) => isShelvable(library.kind)) ?? shelves[0])?.id;
}

/** Fallback label for a Jellyfin connection whose display name is blank (matches jellyfinsource's server-side
 *  fallback), so a connection row is never anonymous. */
const JELLYFIN_CONNECTION_FALLBACK_LABEL = "Jellyfin";

/** One row in the desktop shelf rail and the phone shelves picker. A normal library is its own row; all Jellyfin
 *  views carrying the same `jellyfin_connection_id` collapse into one connection row labelled with the connection
 *  name, keeping the views in server order. A connection row opens the hub (`{ conn: connectionId }`), never its
 *  first view; `libraryId` stays a real view id for the row's identity and kind/glyph. */
export interface ShelfGroup {
  /** Stable row key and sidebar-highlight identity: the library id for a plain shelf, or an internal connection
   *  key for a Jellyfin group (never used as a `lib` query value). */
  key: string;
  /** A real library id for this row: the library itself, or a connection row's first view (identity, not its URL). */
  libraryId: string;
  label: string;
  /** The first view's kind, for choosing the row's glyph on a plain shelf. */
  kind: string;
  /** Every library this row covers, in server order; a plain shelf covers only itself. */
  libraries: LibraryInfo[];
  /** Summed item count across the row's libraries when every count is known. */
  count: number;
  /** Set only for a collapsed Jellyfin connection row. */
  jellyfinConnectionId?: string;
}

/** Collapse Jellyfin views by connection while leaving every other shelf as its own row. The grouping is derived
 *  once here so the desktop sidebar and phone shelves picker cannot disagree about how many rows a connection has. */
export function shelfGroups(libraries: LibraryInfo[] | undefined): ShelfGroup[] {
  const shelves = browsableShelves(libraries);
  const groups: ShelfGroup[] = [];
  const connections = new Map<string, ShelfGroup>();
  for (const library of shelves) {
    const connectionId = library.jellyfin_connection_id?.trim();
    if (connectionId === undefined || connectionId === "") {
      groups.push({
        key: library.id,
        libraryId: library.id,
        label: library.name,
        kind: library.kind,
        libraries: [library],
        count: library.count,
      });
      continue;
    }
    const existing = connections.get(connectionId);
    if (existing === undefined) {
      const group: ShelfGroup = {
        key: `jellyfin-connection:${connectionId}`,
        libraryId: library.id,
        label: library.jellyfin_connection_name?.trim() || JELLYFIN_CONNECTION_FALLBACK_LABEL,
        kind: library.kind,
        libraries: [library],
        count: library.count,
        jellyfinConnectionId: connectionId,
      };
      connections.set(connectionId, group);
      groups.push(group);
      continue;
    }
    existing.libraries.push(library);
    existing.count += library.count;
    if (existing.label === JELLYFIN_CONNECTION_FALLBACK_LABEL) {
      const connectionName = library.jellyfin_connection_name?.trim();
      if (connectionName !== undefined && connectionName !== "") existing.label = connectionName;
    }
  }
  return groups;
}

/** The row that stands for a library: the Jellyfin connection group it belongs to, or its own plain row. */
export function shelfGroupForLibrary(groups: ShelfGroup[], libraryId: string | undefined): ShelfGroup | undefined {
  if (libraryId === undefined) return undefined;
  return groups.find((group) => group.libraries.some((library) => library.id === libraryId));
}

/** One section of a Jellyfin connection's hub screen, its catalogs in server order. */
export interface ConnectionHubSection {
  id: "favorites" | "movies" | "shows" | "files";
  title: string;
  libraries: LibraryInfo[];
}

/** The sections a Jellyfin connection's hub draws, in fixed order: Favorites (virtual libraries H2 adds, marked
 *  `jellyfin_favorite`), Movies (kind movies), Shows (kind tv) and Files (inferred/untyped views). Inferred views
 *  never also count as Movies/Shows, and a favorite virtual library never duplicates into them; empty sections are
 *  omitted so a one-kind connection only shows the rows it actually has. */
export function connectionHubSections(libraries: LibraryInfo[]): ConnectionHubSection[] {
  const favorites = libraries.filter((library) => library.jellyfin_favorite === true);
  const regular = libraries.filter((library) => library.jellyfin_favorite !== true);
  const inferred = regular.filter((library) => library.jellyfin_inferred_kind === true);
  const typed = regular.filter((library) => library.jellyfin_inferred_kind !== true);
  const sections: ConnectionHubSection[] = [
    { id: "favorites", title: "Favorites", libraries: favorites },
    { id: "movies", title: "Movies", libraries: typed.filter((library) => library.kind.toLowerCase() === "movies") },
    { id: "shows", title: "Shows", libraries: typed.filter((library) => library.kind.toLowerCase() === "tv") },
    { id: "files", title: "Files", libraries: inferred },
  ];
  return sections.filter((section) => section.libraries.length > 0);
}
