// features/library/useBooks.ts — the hook for a shelf's book grid. Keyed on libraryId so switching the PillRow
// selection re-fetches (and React Query keeps the previous library's cache warm for a quick switch back).
import { useQuery } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { fetchBooks, type BookInfo } from "./api/books";

export function useBooks(libraryId: string | undefined): AsyncQueryLike<BookInfo[]> {
  const query = useQuery({
    queryKey: ["library", "books", libraryId],
    queryFn: () => fetchBooks(libraryId!),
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
