// features/discover/screens/DiscoverScreen.tsx — Discover redesign (step 4 of 5, 24 Dec 2026).
//
// Artwork is the interface: the page opens on a hero for the item used most recently across reading, listening
// and watching, drawn with the shared DetailHeader pieces, then shows the progress rows and Recently added.
// Empty rows are never rendered; when all three progress sources carry a last-used time they merge into one
// "Pick up where you left off" rail ordered newest-first, otherwise the separate Continue rows stay. Recently
// added's heading links to the library and Browse libraries is always the last row. One failed request leaves the
// rest of the page standing and offers Retry in its own row; a server with no content gets one honest empty state.
import { useNavigate } from "@tanstack/react-router";
import {
  Async,
  BookCard,
  DetailBody,
  EmptyState,
  Heading,
  Page,
  Rail,
  SectionHeading,
  Stack,
} from "../../../ui";
import { usePlayerActions } from "../../player/PlayerContext";
import { BrowseLibraries } from "../BrowseLibraries";
import { ContinueListening } from "../ContinueListening";
import { ContinueWatchingCard } from "../ContinueWatchingCard";
import { DiscoverHero } from "../DiscoverHero";
import { PickUpRow } from "../PickUpRow";
import { useContinueListening, useContinueReading, useContinueWatching, useRecentlyAdded } from "../useDiscover";
import type { ContinueAudio, ContinueVideo } from "../api/progress";
import type { ReadingItem } from "../api/reading";
import type { RecentlyAddedItem } from "../api/recentlyAdded";
import { kindMeta } from "../../library/kinds";
import { shelfGroups, useLibraries } from "../../library/useLibraries";
import { displayTitle, displaySeriesIndex } from "../../library/titles";
import { canResume, combinedProgress, pickHero } from "../hero";

function progressRowVisible(query: {
  data: unknown[] | undefined;
  isLoading: boolean;
  isError: boolean;
}): boolean {
  if (query.data !== undefined) return query.data.length > 0;
  return query.isLoading || query.isError;
}

export function DiscoverScreen() {
  const navigate = useNavigate();
  const libraries = useLibraries();
  const continuing = useContinueReading();
  const listening = useContinueListening();
  const watching = useContinueWatching();
  const recent = useRecentlyAdded();
  const player = usePlayerActions();

  function openRecent(item: RecentlyAddedItem) {
    const kind = item.kind.toLowerCase();
    const itemId = item.item_id || item.id;
    if (kind === "movies") {
      void navigate({ to: "/library/video/$libraryId/$itemId", params: { libraryId: item.library_id, itemId } });
      return;
    }
    if (kind === "tv" || kind === "anime" || kind === "video") {
      if (item.entry_kind === "show") {
        void navigate({ to: "/library/show/$libraryId/$itemId", params: { libraryId: item.library_id, itemId } });
      } else {
        void navigate({ to: "/library/video/$libraryId/$itemId", params: { libraryId: item.library_id, itemId } });
      }
      return;
    }
    if (kind === "music" || kind === "audiobooks" || kind === "podcasts" || kind === "audio") {
      void navigate({ to: "/library/audio/$libraryId/$itemId", params: { libraryId: item.library_id, itemId } });
      return;
    }
    void navigate({ to: "/library/book/$libraryId/$bookId", params: { libraryId: item.library_id, bookId: itemId } });
  }

  function openBook(item: ReadingItem) {
    void navigate({
      to: "/library/book/$libraryId/$bookId",
      params: { libraryId: item.library_id, bookId: item.id },
    });
  }

  function openVideoDetail(item: ContinueVideo) {
    void navigate({
      to: "/library/video/$libraryId/$itemId",
      params: { libraryId: item.libraryId, itemId: item.id },
    });
  }

  function openVideoPlayer(item: ContinueVideo) {
    void navigate({
      to: "/play/$libraryId/$itemId",
      params: { libraryId: item.libraryId, itemId: item.id },
    });
  }

  function playAudio(item: ContinueAudio) {
    if (item.streamUrl === undefined) return;
    player.play({
      id: item.id,
      libraryId: item.libraryId,
      title: item.title,
      subtitle: item.subtitle,
      coverUrl: item.coverUrl,
      streamUrl: item.streamUrl,
      ...(canResume(item.positionSeconds, item.durationSeconds) ? { startAt: item.positionSeconds } : {}),
    });
  }

  const hero = pickHero(continuing.data, listening.data, watching.data);
  const combined = combinedProgress(continuing.data, listening.data, watching.data);
  const combinedEntries = combined !== undefined && combined.length > 0 ? combined : undefined;

  const allProgressEmpty =
    continuing.data !== undefined &&
    continuing.data.length === 0 &&
    listening.data !== undefined &&
    listening.data.length === 0 &&
    watching.data !== undefined &&
    watching.data.length === 0;
  const recentEmpty = recent.data !== undefined && recent.data.length === 0;
  const librariesEmpty = libraries.data !== undefined && shelfGroups(libraries.data).length === 0;
  const serverEmpty = allProgressEmpty && recentEmpty && librariesEmpty;

  const showReadingRow = progressRowVisible(continuing);
  const showListeningRow = progressRowVisible(listening);
  const showWatchingRow = progressRowVisible(watching);
  // While loading/retrying Recently added stays in its place; once settled empty it disappears completely.
  const showRecent = recent.data === undefined || recent.data.length > 0;

  const separateRows = (
    <>
      {showReadingRow && (
        <Stack gap={12}>
          <SectionHeading>Continue reading</SectionHeading>
          <Async query={continuing} skeleton={<Rail label="Continue reading"><div /></Rail>}>
            {(items) => (
              <Rail label="Continue reading">
                {items.map((item) => (
                  <BookCard
                    key={`${item.library_id}/${item.id}`}
                    title={displayTitle(item)}
                    author={item.authors.join(", ") || "Unknown author"}
                    coverUrl={item.cover_url}
                    kindIcon={kindMeta(item.library_kind).icon}
                    seriesIndex={displaySeriesIndex(item) || undefined}
                    progress={item.fraction}
                    onClick={() => openBook(item)}
                  />
                ))}
              </Rail>
            )}
          </Async>
        </Stack>
      )}

      {showListeningRow && (
        <Stack gap={12}>
          <SectionHeading>Continue listening</SectionHeading>
          <Async
            query={listening}
            skeleton={<ContinueListening items={[]} onPlay={player.play} />}
          >
            {(items) => <ContinueListening items={items} onPlay={player.play} />}
          </Async>
        </Stack>
      )}

      {showWatchingRow && (
        <Stack gap={12}>
          <SectionHeading>Continue watching</SectionHeading>
          <Async query={watching} skeleton={<Rail label="Continue watching" variant="wide"><div /></Rail>}>
            {(items) => (
              <Rail label="Continue watching" variant="wide">
                {items.map((item) => (
                  <ContinueWatchingCard
                    key={`${item.libraryId}/${item.id}`}
                    item={item}
                    onClick={() => openVideoDetail(item)}
                  />
                ))}
              </Rail>
            )}
          </Async>
        </Stack>
      )}
    </>
  );

  return (
    <Page wide flush>
      {hero === undefined && (
        <Heading level={1} visuallyHidden>
          Discover
        </Heading>
      )}
      {hero !== undefined && (
        <DiscoverHero entry={hero} onPlayAudio={playAudio} onOpenVideo={openVideoPlayer} />
      )}
      <DetailBody wide>
        {serverEmpty ? (
          <EmptyState
            message="Nothing here yet — add some media to a library and it will show up."
            action={{ label: "Open the library", onClick: () => void navigate({ to: "/library" }) }}
          />
        ) : (
          <Stack gap={24}>
            {combinedEntries !== undefined ? (
              <PickUpRow
                entries={combinedEntries}
                onPlay={player.play}
                onOpenBook={openBook}
                onOpenVideo={openVideoDetail}
              />
            ) : (
              separateRows
            )}

            {showRecent && (
              <Stack gap={12}>
                <SectionHeading to="/library">Recently added</SectionHeading>
                <Async query={recent} skeleton={<Rail label="Recently added"><div /></Rail>}>
                  {(items) => (
                    <Rail label="Recently added">
                      {items.map((item) => (
                        <BookCard
                          key={item.id}
                          title={item.title}
                          author={item.subtitle || item.library_name}
                          coverUrl={item.artwork_url}
                          kindIcon={kindMeta(item.kind).icon}
                          formatLabel={item.count > 1 ? String(item.count) : undefined}
                          onClick={() => openRecent(item)}
                        />
                      ))}
                    </Rail>
                  )}
                </Async>
              </Stack>
            )}

            <BrowseLibraries />
          </Stack>
        )}
      </DetailBody>
    </Page>
  );
}
