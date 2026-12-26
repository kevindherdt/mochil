// features/library/useGroups.ts — the series/authors browse lists, paged against the real endpoints. Real
// libraries are big (1083 series in Light Novels), so this pages rather than fetching everything: a "show more"
// button appends the next window using the server's cursor, so a catalog change between pages cannot duplicate or
// skip a group.
import { useInfiniteQuery } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { fetchGroups, GROUP_PAGE_SIZE, type GroupInfo, type GroupKind } from "./api/groups";

export interface GroupsState {
  query: AsyncQueryLike<GroupInfo[]>;
  hasMore: boolean;
  loadMore: () => void;
  isLoadingMore: boolean;
  /** True when fetching the next page failed; the pages already loaded are still good. */
  loadMoreError: boolean;
}

export function useGroups(kind: GroupKind, libraryId: string | undefined, q = ""): GroupsState {
  const query = useInfiniteQuery({
    queryKey: ["library", "groups", kind, libraryId, q],
    queryFn: ({ pageParam }) => fetchGroups(kind, libraryId!, { q, cursor: pageParam, limit: GROUP_PAGE_SIZE }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor ?? undefined,
    enabled: libraryId !== undefined,
    staleTime: 60_000,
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
