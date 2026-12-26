// features/library/useShelfCounts.ts — how many items each tab on a shelf's filter row would show.
//
// The counts are the server's own totals, not something this client can count: a books shelf is 5,430 rows and only
// one page of 120 is ever in memory, so the only honest answer for "Unread" is the X-Total-Count the server sends
// with a one-row request. Four probe requests of limit=1 are cheaper than any alternative and share React Query's
// cache with the grid itself, so clicking a tab whose count was already fetched is instant.
//
// One hook for both families rather than two: `status=` on /api/books and `played=` on /api/audio are the same idea
// (the server filters by the account's own progress) over different vocabularies, and the screen only ever needs
// "id → count".
import { useQueries } from "@tanstack/react-query";
import { fetchBooksPage } from "./api/books";
import { fetchAudioItems, fetchShows, fetchVideoItems } from "./api/media";

/** A count needs the header only. Asking for one row keeps the payload trivial while still making the server
    compute the real total for this filter. */
const COUNT_PROBE_LIMIT = 1;

export interface ShelfCountParams {
  /** Which endpoint answers: books (catalogue), audio (tracks/episodes), video shelves (videos/shows), or none. */
  source: "catalogue" | "audio" | "videos" | "shows" | "none";
  libraryId: string | undefined;
  /** The tab ids, exactly as the chip row draws them. "all" is the unfiltered total. */
  ids: string[];
  /** The active search text — a count that ignored the search box would contradict the grid under it. */
  q: string;
  /** Inside one podcast show: counts are for that show's episodes, not the whole shelf. */
  feed?: string | undefined;
}

/** id → total, or undefined while that tab's count is still in flight. Chips render without a number until it
    arrives, so the row never shows a 0 it would have to take back. */
export function useShelfCounts({ source, libraryId, ids, q, feed }: ShelfCountParams): Record<string, number | undefined> {
  const results = useQueries({
    queries: ids.map((id) => ({
      queryKey: ["library", "count", source, libraryId, id, q, feed ?? ""],
      queryFn: async (): Promise<number | null> => {
        if (source === "audio") {
          const page = await fetchAudioItems(libraryId!, {
            limit: COUNT_PROBE_LIMIT,
            q: q === "" ? undefined : q,
            played: id === "all" ? undefined : (id as "played" | "unplayed" | "continue"),
            feed,
          });
          return page.total;
        }
        if (source === "videos" || source === "shows") {
          const options = {
            limit: COUNT_PROBE_LIMIT,
            q: q === "" ? undefined : q,
            played: id === "all" ? undefined : (id as "unplayed"),
          };
          const page = source === "videos" ? await fetchVideoItems(libraryId!, options) : await fetchShows(libraryId!, options);
          return page.total;
        }
        const bookFilter = {
          ...(q === "" ? {} : { q }),
          ...(id === "all" ? {} : { status: id as "in_progress" | "unread" | "read" }),
        };
        const page = await fetchBooksPage(libraryId!, bookFilter, undefined, COUNT_PROBE_LIMIT);
        return page.total;
      },
      enabled: source !== "none" && libraryId !== undefined,
      // Counts move when someone finishes a book, not between two glances at the same shelf.
      staleTime: 60_000,
    })),
  });

  return Object.fromEntries(ids.map((id, index) => [id, results[index]?.data ?? undefined]));
}
