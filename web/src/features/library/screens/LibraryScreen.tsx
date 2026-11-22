// features/library/screens/LibraryScreen.tsx — the real Library screen (ui-overhaul-plan.md "Library hub"/§4).
//
// Three views over the same shelf, chosen from the Select in the pill row's trailing slot: All books (default),
// Series, Authors. Series/Author views are real browse lists from /api/series and /api/authors; tapping one
// drills into that group's books via the server's existing ?series= / ?author= filters. Still to come (see
// docs/rewrite-progress.md): FilterChips (needs a backend ?status=), pagination of the book grid itself,
// video/music card families, and remembering the last-viewed shelf and view.
import { useState } from "react";
import { Page, Stack, Inline, Text, Button, PillRow, MediaGrid, BookCard, GroupCard, Menu, Async } from "../../../ui";
import { ScreenHeader } from "../../../shell/ScreenHeader";
import { LayoutList, UserRound } from "lucide-react";
import { useLibraries } from "../useLibraries";
import { useBooks } from "../useBooks";
import { useGroups } from "../useGroups";
import { kindMeta, isBookFamily, isNoteShelf, unbuiltReason } from "../kinds";

type ShelfView = "books" | "series" | "authors";
type GroupView = "series" | "authors";

const VIEW_OPTIONS = [
  { id: "books", label: "All books" },
  { id: "series", label: "Series" },
  { id: "authors", label: "Authors" },
];

export function LibraryScreen() {
  const librariesQuery = useLibraries();
  const [selectedId, setSelectedId] = useState<string | undefined>(undefined);
  const [view, setView] = useState<ShelfView>("books");
  const [drill, setDrill] = useState<{ view: GroupView; name: string } | undefined>(undefined);

  // The switcher lists shelves you can actually browse. This server's configured libraries start with a notes
  // vault (48 items), and landing there made the app open on "isn't built yet" — Kevin: "not sure if landing on
  // notes by default is the best tho i would much prefer libraries and books as first". So a notes shelf never
  // gets a pill at all, and the default selection is the first renderable shelf, which here is Books.
  const libraries = (librariesQuery.data ?? []).filter((library) => !isNoteShelf(library.kind));
  const firstRenderable = libraries.find((library) => isBookFamily(library.kind));
  const activeId = selectedId ?? firstRenderable?.id ?? libraries[0]?.id;
  const activeLibrary = libraries.find((library) => library.id === activeId);
  const activeIsBookFamily = activeLibrary !== undefined && isBookFamily(activeLibrary.kind);
  const grouped = view !== "books" && drill === undefined;

  const filter = drill?.view === "series" ? { series: drill.name } : drill?.view === "authors" ? { author: drill.name } : {};
  const booksQuery = useBooks(activeIsBookFamily ? activeLibrary.id : undefined, filter);
  const seriesQuery = useGroups("series", activeIsBookFamily && grouped && view === "series" ? activeLibrary.id : undefined);
  const authorsQuery = useGroups("authors", activeIsBookFamily && grouped && view === "authors" ? activeLibrary.id : undefined);
  const groups = view === "authors" ? authorsQuery : seriesQuery;

  // Switching shelf or view drops any open drill-down: "Ancient Egypt" only means something inside Books → Series.
  function selectLibrary(id: string) {
    setSelectedId(id);
    setDrill(undefined);
  }
  function selectView(next: string) {
    setView(next as ShelfView);
    setDrill(undefined);
  }

  return (
    <>
      <ScreenHeader>
        <Stack gap={8}>
          <Async query={librariesQuery} empty={(items) => items.length === 0} emptyMessage="No libraries configured yet.">
            {() => (
              <PillRow
                items={libraries.map((library) => ({ id: library.id, label: library.name, icon: kindMeta(library.kind).icon }))}
                activeId={activeId}
                onSelect={selectLibrary}
                trailing={activeIsBookFamily ? <Menu label="Browse by" icon={LayoutList} items={VIEW_OPTIONS} activeId={view} onSelect={selectView} /> : undefined}
              />
            )}
          </Async>

          {drill && (
            <Inline gap={8} align="center">
              <Button variant="secondary" onClick={() => setDrill(undefined)}>
                ← All {drill.view}
              </Button>
              <Text size="13" muted>{drill.name}</Text>
            </Inline>
          )}
        </Stack>
      </ScreenHeader>

      <Page>
        <Stack gap={16}>
          {activeLibrary && !activeIsBookFamily ? (
            <Text muted>
              {activeLibrary.name} isn't built yet — {unbuiltReason(activeLibrary.kind)}.
            </Text>
        ) : !grouped ? (
          <Async query={booksQuery} empty={(items) => items.length === 0} emptyMessage={drill ? "This group has no books." : "No books in this shelf yet."}>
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
        ) : (
          <Stack gap={12}>
            <Async
              query={groups.query}
              empty={(items) => items.length === 0}
              emptyMessage={view === "series" ? "No series in this shelf." : "No authors in this shelf."}
            >
              {(items) => (
                <MediaGrid>
                  {items.map((group) => (
                    <GroupCard
                      key={group.name}
                      name={group.name}
                      count={group.count}
                      coverUrl={group.cover_url}
                      stack={view === "series"}
                      kindIcon={view === "authors" ? UserRound : undefined}
                      onClick={() => setDrill({ view: view === "series" ? "series" : "authors", name: group.name })}
                    />
                  ))}
                </MediaGrid>
              )}
            </Async>
            {groups.hasMore && (
              <Inline gap={8}>
                <Button variant="secondary" onClick={groups.loadMore} disabled={groups.isLoadingMore}>
                  {groups.isLoadingMore ? "Loading…" : "Show more"}
                </Button>
              </Inline>
            )}
          </Stack>
        )}
        </Stack>
      </Page>
    </>
  );
}
