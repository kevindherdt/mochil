// features/library/screens/LibraryScreen.tsx — the real Library screen (ui-overhaul-plan.md "Library hub"/§4).
//
// Three views over the same shelf, chosen from the Select in the pill row's trailing slot: All books (default),
// Series, Authors. Series/Author views are real browse lists from /api/series and /api/authors; tapping one
// drills into that group's books via the server's existing ?series= / ?author= filters. Still to come (see
// docs/rewrite-progress.md): FilterChips (needs a backend ?status=), pagination of the book grid itself,
// video/music card families, and remembering the last-viewed shelf and view.
import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Page, Stack, Inline, Text, Button, PillRow, MediaGrid, MediaList, BookCard, GroupCard, Menu, IconButton, SearchField, FilterChips, Async } from "../../../ui";
import { ScreenHeader } from "../../../shell/ScreenHeader";
import { Layers, Search, Sparkles, UserRound, X } from "lucide-react";
import { useLibraries } from "../useLibraries";
import { useBooks } from "../useBooks";
import { MediaShelf } from "../MediaShelf";
import { useGroups } from "../useGroups";
import { useAiEnabled } from "../../../lib/useModules";
import { kindMeta, libraryIcon, cardFamily, isShelvable, isNoteShelf, shelfSource, unbuiltReason } from "../kinds";
import { displayTitle, displaySeriesIndex } from "../titles";

type ShelfView = "books" | "series" | "authors";
type GroupView = "series" | "authors";

type StatusFilter = "all" | "in_progress" | "unread" | "read";

/** The sheet's chip row, as the plan states it: a filter over the shelf, with Audio Synced / Light Novels left out. */
const STATUS_CHIPS = [
  { id: "all", label: "All" },
  { id: "in_progress", label: "In Progress" },
  { id: "unread", label: "Unread" },
];

const VIEW_MENU_ITEMS = [
  { id: "books", label: "All books", section: "Show" },
  { id: "series", label: "Series", section: "Show" },
  { id: "authors", label: "Authors", section: "Show" },
  { id: "grid", label: "Covers", section: "Layout" },
  { id: "list", label: "List", section: "Layout" },
];

export function LibraryScreen() {
  const librariesQuery = useLibraries();
  const [selectedId, setSelectedId] = useState<string | undefined>(undefined);
  const [view, setView] = useState<ShelfView>("books");
  const [drill, setDrill] = useState<{ view: GroupView; name: string } | undefined>(undefined);
  const [layout, setLayout] = useState<"grid" | "list">("grid");
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchText, setSearchText] = useState("");
  const [searchQuery, setSearchQuery] = useState("");
  const [status, setStatus] = useState<StatusFilter>("all");
  const aiEnabled = useAiEnabled();
  const navigate = useNavigate();

  // Debounced: the server's ?q= is a real query, so typing shouldn't fire one request per keystroke.
  useEffect(() => {
    const timer = setTimeout(() => setSearchQuery(searchText.trim()), 250);
    return () => clearTimeout(timer);
  }, [searchText]);

  // The switcher lists shelves you can actually browse. This server's configured libraries start with a notes
  // vault (48 items), and landing there made the app open on "isn't built yet" — Kevin: "not sure if landing on
  // notes by default is the best tho i would much prefer libraries and books as first". So a notes shelf never
  // gets a pill at all, and the default selection is the first renderable shelf, which here is Books.
  const libraries = (librariesQuery.data ?? []).filter((library) => !isNoteShelf(library.kind));
  const firstRenderable = libraries.find((library) => isShelvable(library.kind));
  const activeId = selectedId ?? firstRenderable?.id ?? libraries[0]?.id;
  const activeLibrary = libraries.find((library) => library.id === activeId);
  const family = activeLibrary === undefined ? "none" : cardFamily(activeLibrary.kind);
  const activeIsShelvable = family !== "none";
  /** Music shelves browse as one grid of square artwork — the series/author groupings are a book idea and the
      endpoint would answer them for a music library with an empty list. */
  // Groupings (series/authors) are a catalogue idea: /api/series knows the book store, so offering it over an
  // audio or video shelf promises a list the endpoint cannot answer.
  const catalogueShelf = activeLibrary !== undefined && shelfSource(activeLibrary.kind) === "catalogue";
  const grouped = view !== "books" && drill === undefined && catalogueShelf;
  /** What this shelf calls its items. A music shelf with "No books in this shelf yet." was telling a visible lie
      about what the reader was looking at — the card family is already known here, so the sentence uses it. */
  const noun =
    family === "music"
      ? "albums"
      : family === "video"
        ? "titles"
        : activeLibrary?.kind.toLowerCase() === "audiobooks"
          ? "audiobooks"
          : "books";

  const filter = {
    ...(drill?.view === "series" ? { series: drill.name } : {}),
    ...(drill?.view === "authors" ? { author: drill.name } : {}),
    ...(searchQuery !== "" ? { q: searchQuery } : {}),
    ...(status !== "all" ? { status: status as "in_progress" | "unread" | "read" } : {}),
  };
  const shelfId = activeLibrary !== undefined && activeIsShelvable ? activeLibrary.id : undefined;
  const books = useBooks(shelfId, filter);
  const seriesQuery = useGroups("series", grouped && view === "series" ? shelfId : undefined);
  const authorsQuery = useGroups("authors", grouped && view === "authors" ? shelfId : undefined);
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
  /** One menu, two axes: "books|series|authors" changes the browse mode, "grid|list" only the layout. */
  function selectBrowseOrLayout(id: string) {
    if (id === "grid" || id === "list") {
      setLayout(id);
      return;
    }
    selectView(id);
  }

  return (
    <>
      <ScreenHeader>
        <Stack gap={8}>
          <Async query={librariesQuery} empty={(items) => items.length === 0} emptyMessage="No libraries configured yet.">
            {() => (
              <PillRow
                items={libraries.map((library) => ({ id: library.id, label: library.name, icon: libraryIcon(library.kind, library.id) }))}
                activeId={activeId}
                onSelect={selectLibrary}
              />
            )}
          </Async>

          {/* The action row under the pills: the reading-status filter on the left, the icon cluster on the right
              (mock-up: search, view, AI at the right edge; the chips row is stated as a filter, not navigation).
              The chips only exist for the plain book list — Series/Authors are groupings, not a reading state, and
              showing a status filter there would promise something the endpoint can't answer. */}
          {activeIsShelvable && (
            <div style={{ display: "flex", alignItems: "center", gap: "var(--space-8)" }}>
              {searchOpen ? (
                <>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <SearchField value={searchText} onChange={setSearchText} placeholder="Search this shelf" />
                  </div>
                  <IconButton
                    icon={X}
                    label="Close search"
                    onClick={() => {
                      setSearchOpen(false);
                      setSearchText("");
                    }}
                  />
                </>
              ) : (
                <>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    {view === "books" && !drill && catalogueShelf && (
                      <FilterChips items={STATUS_CHIPS} activeId={status} onSelect={(id) => setStatus(id as StatusFilter)} />
                    )}
                  </div>
                  <IconButton icon={Search} label="Search" onClick={() => setSearchOpen(true)} />
                  <Menu
                    label="Browse and layout"
                    icon={Layers}
                    items={catalogueShelf ? VIEW_MENU_ITEMS : VIEW_MENU_ITEMS.filter((item) => item.section === "Layout")}
                    activeIds={[view, layout]}
                    onSelect={selectBrowseOrLayout}
                  />
                  {aiEnabled && (
                    <IconButton icon={Sparkles} label="Ask the AI about this library" onClick={() => navigate({ to: "/lyana" })} />
                  )}
                </>
              )}
            </div>
          )}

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
          {activeLibrary && !activeIsShelvable ? (
            <Text muted>
              {activeLibrary.name} isn't built yet — {unbuiltReason(activeLibrary.kind)}.
            </Text>
        ) : activeLibrary !== undefined && shelfSource(activeLibrary.kind) !== "catalogue" ? (
          /* Video and audio shelves: /api/videos, /api/video-shows and /api/audio. Their own component, because
             the catalogue endpoints count 0 for a 1388-track music library (see api/media.ts). */
          <MediaShelf
            libraryId={activeLibrary.id}
            kind={activeLibrary.kind}
            source={shelfSource(activeLibrary.kind) as Exclude<ReturnType<typeof shelfSource>, "catalogue">}
            card={family === "music" ? "music" : "book"}
            q={searchQuery}
            layout={layout}
            noun={noun}
          />
        ) : !grouped ? (
          <Stack gap={16}>
          <Async query={books.query} empty={(items) => items.length === 0} emptyMessage={
                (drill
                  ? "This group has no books."
                  : searchQuery !== ""
                    ? `No ${noun} match "${searchQuery}".`
                    : status === "in_progress"
                      ? `No ${noun} in progress.`
                      : status === "unread"
                        ? `Every item here has been opened.`
                        : status === "read"
                          ? `No finished ${noun} yet.`
                          : `No ${noun} in this shelf yet.`) as string
              }>
            {(items) =>
              layout === "grid" ? (
                <MediaGrid>
                  {items.map((book) => (
                    <BookCard
                      key={book.id}
                      title={displayTitle(book)}
                      author={book.authors.join(", ") || "Unknown author"}
                      coverUrl={book.cover_url}
                      kindIcon={kindMeta(book.library_kind).icon}
                      seriesIndex={displaySeriesIndex(book) || undefined}
                      progress={book.reading_progress?.finished ? undefined : book.reading_progress?.fraction}
                      finished={book.reading_progress?.finished}
                      onClick={() => void navigate({ to: "/library/book/$libraryId/$bookId", params: { libraryId: book.library_id, bookId: book.id } })}
                    />
                  ))}
                </MediaGrid>
              ) : (
                <MediaList
                  items={items.map((book) => ({
                    id: book.id,
                    title: displayTitle(book),
                    subtitle: book.authors.join(", ") || "Unknown author",
                    coverUrl: book.cover_url,
                    progress: book.reading_progress?.fraction,
                    finished: book.reading_progress?.finished,
                    onClick: () => void navigate({ to: "/library/book/$libraryId/$bookId", params: { libraryId: book.library_id, bookId: book.id } }),
                  }))}
                />
              )
            }
          </Async>
          {books.hasMore && (
            /* Same control as the grouped lists: the shelf is paged by the server's cursor, so "Show more" is the
               whole of the paging UI. No page numbers and no infinite scroll — a 5430-book shelf would fire
               hundreds of cover requests while the reader is still scanning the first screen. */
            <Inline align="center" gap={8}>
              <Button variant="secondary" onClick={books.loadMore} disabled={books.isLoadingMore}>
                {books.isLoadingMore ? "Loading…" : "Show more"}
              </Button>
            </Inline>
          )}
          </Stack>
        ) : (
          <Stack gap={12}>
            <Async
              query={groups.query}
              empty={(items) => items.length === 0}
              emptyMessage={view === "series" ? "No series in this shelf." : "No authors in this shelf."}
            >
              {(items) => (
                layout === "list" ? (
                  <MediaList
                    items={items.map((group) => ({
                      id: group.name,
                      title: group.name,
                      subtitle: group.count === 1 ? "1 book" : `${group.count} books`,
                      coverUrl: group.cover_url ?? "",
                      onClick: () => setDrill({ view: view === "series" ? "series" : "authors", name: group.name }),
                    }))}
                  />
                ) : (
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
                )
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
