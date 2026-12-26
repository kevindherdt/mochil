// features/library/useShelfMedia.ts — one hook for the shelves that are not /api/books: video and audio. It picks
// the endpoint from the library kind, pages audio with its server cursor (X-Next-Cursor) and video/shows with
// limit/offset + X-Total-Count (they have no cursor), and normalises to ShelfItem so the screen has one shape.
//
// The dispatch lives here rather than in the screen because it is server knowledge: which store a kind lives in is
// a fact about this server, not about the phone grid that draws it.
import { useInfiniteQuery } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { fetchAudioItems, fetchShows, fetchVideoItems, type ShelfItem } from "./api/media";
import type { ShelfSource } from "./kinds";
import { fetchAfterVideoPreferenceWrites } from "../../lib/videoPreferenceRefresh";

export const MEDIA_PAGE_SIZE = 120;

export interface ShelfMediaState {
  query: AsyncQueryLike<ShelfItem[]>;
  hasMore: boolean;
  loadMore: () => void;
  isLoadingMore: boolean;
  /** True when fetching the next page failed; the pages already loaded are still good. */
  loadMoreError: boolean;
}

/** Audio-only ordering/filtering. Both are the server's parameters, so they are part of the query key — changing
 *  "unplayed" must refetch page 1, not filter the pages already loaded in the browser. */
export interface ShelfAudioFilter {
  sort?: "title" | "recent" | "oldest" | undefined;
  played?: "played" | "unplayed" | "continue" | undefined;
  /** Drill into one podcast show. */
  feed?: string | undefined;
}

/** Video shelves have the same server-side played filter: All omits it, Unwatched sends played=unplayed. */
export interface ShelfVideoFilter {
  played?: "unplayed" | undefined;
}

export function useShelfMedia(
  libraryId: string | undefined,
  source: Exclude<ShelfSource, "catalogue">,
  q = "",
  audio: ShelfAudioFilter = {},
  video: ShelfVideoFilter = {},
): ShelfMediaState {
  const sort = audio.sort ?? "title";
  const played = audio.played;
  const feed = audio.feed;
  const videoPlayed = video.played;
  const query = useInfiniteQuery({
    queryKey: ["library", "media", libraryId, source, q, sort, played ?? "", feed ?? "", videoPlayed ?? ""],
    queryFn: ({ pageParam }) => {
      if (source === "audio") {
        const cursor = typeof pageParam === "string" ? pageParam : undefined;
        return fetchAudioItems(libraryId!, { q, cursor, limit: MEDIA_PAGE_SIZE, sort, played, feed });
      }
      const offset = typeof pageParam === "number" ? pageParam : 0;
      const options = { q, offset, limit: MEDIA_PAGE_SIZE, played: videoPlayed };
      if (source === "shows") return fetchShows(libraryId!, options);
      return fetchAfterVideoPreferenceWrites(() => fetchVideoItems(libraryId!, options));
    },
    initialPageParam: (source === "audio" ? null : 0) as string | number | null,
    // Audio pages follow the server's cursor, so a track added or removed between pages cannot duplicate/skip
    // rows. The video/show endpoints have no cursor: their offset paging ends when the next window would start
    // past the reported total (keeps the last window reachable when a shelf is an exact multiple of 120).
    getNextPageParam: (lastPage, allPages) => {
      if (source === "audio") return lastPage.nextCursor ?? undefined;
      const loaded = allPages.reduce((count, page) => count + page.items.length, 0);
      if (lastPage.total !== null) return loaded < lastPage.total ? loaded : undefined;
      return lastPage.items.length === MEDIA_PAGE_SIZE ? loaded : undefined;
    },
    enabled: libraryId !== undefined,
    staleTime: 60_000,
    structuralSharing: false,
    // Keep loaded pages through a trip to a detail screen so Back returns to the same shelf, not page one.
    gcTime: 30 * 60_000,
  });

  const items = query.data?.pages.flatMap((page) => page.items) ?? [];

  return {
    query: {
      data: query.data === undefined ? undefined : items,
      isLoading: query.isLoading,
      isError: query.isError,
      error: query.error,
      refetch: () => void query.refetch(),
    },
    hasMore: query.hasNextPage,
    loadMore: () => void query.fetchNextPage(),
    isLoadingMore: query.isFetchingNextPage,
    loadMoreError: query.isFetchNextPageError,
  };
}
