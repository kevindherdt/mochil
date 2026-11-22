// features/library/screens/LibraryScreen.tsx — the first real Library screen (ui-overhaul-plan.md "Library
// hub"/§4). Scope for this slice, deliberately: a real PillRow switching real libraries, real BookCard grid
// for book-family shelves (books/audio/manga/comics/documents). Not yet done, noted in docs/rewrite-progress.md:
// video/music libraries (their own card types), FilterChips wiring (needs ?status= on the backend, which
// doesn't exist yet), pagination past the first page, and remembering the last-viewed shelf across visits.
import { useState } from "react";
import { Page, Stack, Text, PillRow, MediaGrid, BookCard, Async } from "../../../ui";
import { useLibraries } from "../useLibraries";
import { useBooks } from "../useBooks";
import { kindMeta, isBookFamily, unbuiltReason } from "../kinds";

export function LibraryScreen() {
  const librariesQuery = useLibraries();
  const [selectedId, setSelectedId] = useState<string | undefined>(undefined);

  const libraries = librariesQuery.data ?? [];
  // Land on a shelf that can actually render. This server's first configured library is a notes vault
  // (`vault`, 48 items), so "libraries[0]" opened the app on "isn't built yet" instead of books — the count of
  // renderable shelves is what matters for a default, not the configured order.
  const firstRenderable = libraries.find((library) => isBookFamily(library.kind));
  const activeId = selectedId ?? firstRenderable?.id ?? libraries[0]?.id;
  const activeLibrary = libraries.find((library) => library.id === activeId);
  const activeIsBookFamily = activeLibrary !== undefined && isBookFamily(activeLibrary.kind);
  const booksQuery = useBooks(activeIsBookFamily ? activeLibrary.id : undefined);

  return (
    <Page>
      <Stack gap={16}>
        <Async query={librariesQuery} empty={(items) => items.length === 0} emptyMessage="No libraries configured yet.">
          {(items) => (
            <PillRow
              items={items.map((library) => ({ id: library.id, label: library.name, icon: kindMeta(library.kind).icon }))}
              activeId={activeId}
              onSelect={setSelectedId}
            />
          )}
        </Async>

        {activeLibrary && !activeIsBookFamily ? (
          <Text muted>
            {activeLibrary.name} isn't built yet — {unbuiltReason(activeLibrary.kind)}.
          </Text>
        ) : (
          <Async query={booksQuery} empty={(items) => items.length === 0} emptyMessage="No books in this shelf yet.">
            {(items) => (
              <MediaGrid>
                {items.map((book) => (
                  <BookCard
                    key={book.id}
                    title={book.title}
                    author={book.authors.join(", ") || "Unknown author"}
                    coverUrl={book.cover_url}
                    kindIcon={kindMeta(book.library_kind).icon}
                    seriesIndex={book.series_index}
                    progress={book.reading_progress?.finished ? undefined : book.reading_progress?.fraction}
                    finished={book.reading_progress?.finished}
                  />
                ))}
              </MediaGrid>
            )}
          </Async>
        )}
      </Stack>
    </Page>
  );
}
