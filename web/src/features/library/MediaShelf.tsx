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
// What a tap does is a third, separate question (Kevin's correction, 22 Nov): a video/show has nowhere to go but
// a detail page, but an audio item has nowhere to "open" at all — tapping a track should start playing it on the
// spot, the same as any music app, not push a subpage with nothing on it but a play button. Only the mini
// player's own "now playing" bar opens the detail/now-playing screen (features/player/MiniPlayer.tsx).
//
// No stylesheet here on purpose — law L2: a feature component arranges primitives, and every size comes from them.
import { useNavigate } from "@tanstack/react-router";
import { Async, AutoLoadMore, BookCard, FileCard, MediaGrid, MediaList, MusicCard } from "../../ui";
import type { ShelfSource } from "./kinds";
import type { ShelfItem } from "./api/media";
import { useShelfMedia, type ShelfAudioFilter, type ShelfVideoFilter } from "./useShelfMedia";
import { usePlayerActions, usePlayerStatus } from "../player/PlayerContext";
import { nowPlayingStateFor } from "../player/nowPlaying";

export interface MediaShelfProps {
  libraryId: string;
  source: Exclude<ShelfSource, "catalogue">;
  /** `music` = square artwork; `book` = 2:3, used for films and audiobooks. */
  card: "book" | "music";
  /** An inferred/untyped Jellyfin view: loose release files, drawn as filename cards instead of posters. */
  inferredKind?: boolean;
  q: string;
  layout: "grid" | "list";
  /** "titles", "albums", "audiobooks" — the empty state names what the shelf holds. */
  noun: string;
  /** Audio shelves only: the server-side ordering and played filter (podcasts, audiobooks). */
  audio?: ShelfAudioFilter;
  /** Video shelves only: the server-side played filter (All | Unwatched). */
  video?: ShelfVideoFilter;
}

export function MediaShelf({ libraryId, source, card, inferredKind = false, q, layout, noun, audio, video }: MediaShelfProps) {
  const shelf = useShelfMedia(libraryId, source, q, audio, video);
  const navigate = useNavigate();
  const player = usePlayerActions();
  const status = usePlayerStatus();

  // Audio plays the *shelf* from the tapped track, not the track alone. Playing a single item left the queue empty,
  // so "ended" had nowhere to go and the shelf could never advance by itself — the one thing a music library is
  // expected to do. Shows and videos still have a real detail page to go to.
  const playFrom = (list: ShelfItem[], index: number): void => {
    const tracks = list.flatMap((entry) =>
      entry.streamUrl === undefined
        ? []
        : [
            {
              id: entry.id,
              libraryId,
              title: entry.title,
              subtitle: entry.subtitle,
              coverUrl: entry.coverUrl,
              formatLabel: entry.formatLabel,
              streamUrl: entry.streamUrl,
              startAt: entry.positionSeconds,
            },
          ],
    );
    const tapped = list[index];
    if (tapped === undefined) return;
    const startAt = tracks.findIndex((candidate) => candidate.id === tapped.id && candidate.libraryId === libraryId);
    if (startAt === -1) return;
    player.playQueue(tracks, startAt);
  };

  const open = (item: ShelfItem, index: number, list: ShelfItem[]): void => {
    if (source === "shows") {
      void navigate({ to: "/library/show/$libraryId/$itemId", params: { libraryId, itemId: item.id } });
      return;
    }
    if (source === "videos") {
      void navigate({ to: "/library/video/$libraryId/$itemId", params: { libraryId, itemId: item.id } });
      return;
    }
    if (item.streamUrl === undefined) return; // the server always sends one for /api/audio; defensive only
    playFrom(list, index);
  };

  /** The detail route for a filename card's real link. An inferred view is still a tv/movies library, so it
      opens the show or video detail screen the same way a poster card does. */
  const detailPath = (item: ShelfItem): string =>
    source === "shows"
      ? `/library/show/${encodeURIComponent(libraryId)}/${encodeURIComponent(item.id)}`
      : `/library/video/${encodeURIComponent(libraryId)}/${encodeURIComponent(item.id)}`;

  return (
    <>
      <Async query={shelf.query} empty={(items) => items.length === 0} emptyMessage={q !== "" ? `No ${noun} match "${q}".` : `No ${noun} in this shelf yet.`}>
        {(items) =>
          card === "music" ? (
            layout === "list" ? (
              <MediaList
                items={items.map((item, index) => ({
                  id: item.id,
                  title: item.title,
                  subtitle: item.subtitle,
                  coverUrl: item.coverUrl,
                  // A podcast episode is long-form and is resumed like a book, so the list shows the same bar.
                  progress: item.progress,
                  finished: item.finished,
                  nowPlaying: source === "audio" ? nowPlayingStateFor(status, { id: item.id, libraryId }) : undefined,
                  onClick: () => open(item, index, items),
                }))}
              />
            ) : (
              /* Square artwork, no progress chrome and no format strip — plan B2's music card. */
              <MediaGrid>
                {items.map((item, index) => (
                  <MusicCard
                    key={item.id}
                    title={item.title}
                    artist={item.subtitle || "Unknown artist"}
                    coverUrl={item.coverUrl}
                    nowPlaying={source === "audio" ? nowPlayingStateFor(status, { id: item.id, libraryId }) : undefined}
                    onClick={() => open(item, index, items)}
                  />
                ))}
              </MediaGrid>
            )
          ) : layout === "list" ? (
            <MediaList
              items={items.map((item, index) => ({
                id: item.id,
                title: item.title,
                subtitle: item.subtitle,
                coverUrl: inferredKind ? "" : item.coverUrl,
                leadingIcon: inferredKind ? "file" : undefined,
                progress: item.progress,
                finished: item.finished,
                nowPlaying: source === "audio" ? nowPlayingStateFor(status, { id: item.id, libraryId }) : undefined,
                onClick: () => open(item, index, items),
              }))}
            />
          ) : inferredKind ? (
            /* A loose-file folder has no artwork to reserve poster space for: text-first filename cards with a
               file glyph, still a real link to the item detail. */
            <MediaGrid>
              {items.map((item) => (
                <FileCard
                  key={item.id}
                  title={item.title}
                  subtitle={item.subtitle}
                  icon="file"
                  to={detailPath(item)}
                />
              ))}
            </MediaGrid>
          ) : (
            /* A poster is 2:3 like a cover, so the book card is the right card — the resolution label reuses the
               slot the cover glyph strip already had. */
            <MediaGrid>
              {items.map((item, index) => (
                <BookCard
                  key={item.id}
                  title={item.title}
                  author={item.subtitle}
                  coverUrl={item.coverUrl}
                  formatLabel={item.formatLabel}
                  progress={item.progress}
                  finished={item.finished}
                  nowPlaying={source === "audio" ? nowPlayingStateFor(status, { id: item.id, libraryId }) : undefined}
                  onClick={() => open(item, index, items)}
                />
              ))}
            </MediaGrid>
          )
        }
      </Async>
      <AutoLoadMore
        hasMore={shelf.hasMore}
        isLoadingMore={shelf.isLoadingMore}
        isError={shelf.loadMoreError}
        onLoadMore={shelf.loadMore}
      />
    </>
  );
}
