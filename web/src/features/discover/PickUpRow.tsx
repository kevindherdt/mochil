// features/discover/PickUpRow.tsx — "Pick up where you left off": the single newest-first row of wide cards shown
// when every progress source carries a last-used time (read, listened to and watched items share one rail).
import { Rail, SectionHeading, Stack, WideCard } from "../../ui";
import { displayTitle } from "../library/titles";
import type { NowPlayingTrack } from "../player/PlayerContext";
import type { ContinueAudio, ContinueVideo } from "./api/progress";
import type { ReadingItem } from "./api/reading";
import { ContinueListeningCard } from "./ContinueListening";
import { ContinueWatchingCard } from "./ContinueWatchingCard";
import { readingTimeLeft, type ProgressEntry } from "./hero";

export interface PickUpRowProps {
  entries: ProgressEntry[];
  onPlay: (track: NowPlayingTrack) => void;
  onOpenBook: (item: ReadingItem) => void;
  onOpenVideo: (item: ContinueVideo) => void;
}

export function PickUpRow({ entries, onPlay, onOpenBook, onOpenVideo }: PickUpRowProps) {
  return (
    <Stack gap={12}>
      <SectionHeading>Pick up where you left off</SectionHeading>
      <Rail label="Pick up where you left off" variant="wide">
        {entries.map((entry) => {
          if (entry.kind === "reading") {
            const item = entry.item;
            return (
              <WideCard
                key={`reading-${item.library_id}/${item.id}`}
                title={displayTitle(item)}
                detail={item.authors.join(", ") || "Unknown author"}
                timeLeft={readingTimeLeft(item.fraction)}
                artworkUrl={item.cover_url}
                wholeArtwork
                progress={item.fraction > 0 ? item.fraction : undefined}
                onClick={() => onOpenBook(item)}
              />
            );
          }
          if (entry.kind === "listening") {
            const item: ContinueAudio = entry.item;
            return (
              <ContinueListeningCard
                key={`listening-${item.libraryId}/${item.id}`}
                item={item}
                onPlay={onPlay}
              />
            );
          }
          const item: ContinueVideo = entry.item;
          return (
            <ContinueWatchingCard
              key={`watching-${item.libraryId}/${item.id}`}
              item={item}
              onClick={() => onOpenVideo(item)}
            />
          );
        })}
      </Rail>
    </Stack>
  );
}
