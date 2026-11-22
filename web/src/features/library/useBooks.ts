// features/library/useBooks.ts — the hook for a shelf's book grid. Keyed on library + drill-down filter so
// switching the PillRow selection (or opening one series/author) re-fetches, while React Query keeps the
// previous view's cache warm for a quick switch back.
import { useQuery } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { fetchBooks, type BookFilter, type BookInfo } from "./api/books";

export function useBooks(libraryId: string | undefined, filter: BookFilter = {}): AsyncQueryLike<BookInfo[]> {
  const query = useQuery({
    queryKey: ["library", "books", libraryId, filter.series ?? "", filter.author ?? "", filter.q ?? "", filter.status ?? ""],
    queryFn: () => fetchBooks(libraryId!, filter),
    enabled: libraryId !== undefined,
    staleTime: 30_000,
  });
  return {
    data: query.data,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}
