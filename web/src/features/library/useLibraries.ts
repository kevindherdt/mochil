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
