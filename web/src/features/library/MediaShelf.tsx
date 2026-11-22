// features/library/MediaShelf.tsx — the shelves served by their own endpoints rather than /api/books (see
// api/media.ts). Two independent questions decide how a shelf draws, and they genuinely differ:
//
//   * **where the items come from** — `audio`, `videos` or `shows` (kinds.ts's shelfSource);
//   * **which card draws them** — the book card (2:3 poster, right for a film and for an audiobook) or the square
//     music card.
//
// Audiobooks are the case that proves they're separate: 410 audio files, zero catalogue rows, drawn with the book
// card. Treating "audio" as one family made that shelf look empty.
//
// No stylesheet here on purpose — law L2: a feature component arranges primitives, and every size comes from them.
import { useNavigate } from "@tanstack/react-router";
import {
  Async,
  Button,
  BookCard,
  Inline,
  MediaGrid,
  MediaList,
  MusicCard,
} from "../../ui";
import { kindMeta } from "./kinds";
import type { ShelfSource } from "./kinds";
import { useShelfMedia } from "./useShelfMedia";

export interface MediaShelfProps {
  libraryId: string;
  /** The library's kind, for the card's glyph. */
  kind: string;
  source: Exclude<ShelfSource, "catalogue">;
  /** `music` = square artwork; `book` = 2:3, used for films and audiobooks. */
  card: "book" | "music";
  q: string;
  layout: "grid" | "list";
  /** "titles", "albums", "audiobooks" — the empty state names what the shelf holds. */
  noun: string;
}

export function MediaShelf({
  libraryId,
  kind,
  source,
  card,
  q,
  layout,
  noun,
}: MediaShelfProps) {
  const shelf = useShelfMedia(libraryId, source, q);
  const icon = kindMeta(kind).icon;
  const navigate = useNavigate();

  // Where a card opens is a function of the data source, not of which card draws it: an audiobook (card="book",
  // source="audio") opens the same audio detail screen a music track does — they're both /api/audio rows.
  const open = (itemId: string): void => {
    if (source === "shows")
      void navigate({
        to: "/library/show/$libraryId/$itemId",
        params: { libraryId, itemId },
      });
    else if (source === "videos")
      void navigate({
        to: "/library/video/$libraryId/$itemId",
        params: { libraryId, itemId },
      });
    else
      void navigate({
        to: "/library/audio/$libraryId/$itemId",
        params: { libraryId, itemId },
      });
  };

  return (
    <>
      <Async
        query={shelf.query}
        empty={(items) => items.length === 0}
        emptyMessage={
          q !== ""
            ? `No ${noun} match "${q}".`
            : `No ${noun} in this shelf yet.`
        }
      >
        {(items) =>
          card === "music" ? (
            /* Square artwork, no progress chrome, format strip (FLAC/MP3) on the artwork — plan B2's music card. */
            <MediaGrid>
              {items.map((item) => (
                <MusicCard
                  key={item.id}
                  title={item.title}
                  artist={item.subtitle || "Unknown artist"}
                  coverUrl={item.coverUrl}
                  formatLabel={item.formatLabel}
                  kindIcon={icon}
                  onClick={() => open(item.id)}
                />
              ))}
            </MediaGrid>
          ) : layout === "list" ? (
            <MediaList
              items={items.map((item) => ({
                id: item.id,
                title: item.title,
                subtitle: item.subtitle,
                coverUrl: item.coverUrl,
                progress: item.progress,
                finished: item.finished,
                onClick: () => open(item.id),
              }))}
            />
          ) : (
            /* A poster is 2:3 like a cover, so the book card is the right card — the resolution label reuses the
             slot the cover glyph strip already had. */
            <MediaGrid>
              {items.map((item) => (
                <BookCard
                  key={item.id}
                  title={item.title}
                  author={item.subtitle}
                  coverUrl={item.coverUrl}
                  kindIcon={icon}
                  formatLabel={item.formatLabel}
                  progress={item.progress}
                  finished={item.finished}
                  onClick={() => open(item.id)}
                />
              ))}
            </MediaGrid>
          )
        }
      </Async>
      {shelf.hasMore && (
        <Inline align="center" gap={8}>
          <Button
            variant="secondary"
            onClick={shelf.loadMore}
            disabled={shelf.isLoadingMore}
          >
            {shelf.isLoadingMore ? "Loading…" : "Show more"}
          </Button>
        </Inline>
      )}
    </>
  );
}
