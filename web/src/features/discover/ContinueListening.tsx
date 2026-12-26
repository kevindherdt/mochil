// ContinueListening — the "Continue listening" rail on Discover, using the same wide rail and wide card as
// Continue watching.
//
// Why the wide card (24 Dec 2026, Kevin with desktop screenshots): the 7 Dec decision drew Continue listening as
// small boxed list rows (~540x90 with a 60px thumbnail) beside rows of large artwork, so the rail looked like a
// different page bolted in. Continue listening now shares the 16:9 WideCard and the wide Rail with Continue
// watching: title below, second line with author on the left and time left on the right, progress bar flush with
// the artwork's bottom edge. Audio covers are square or portrait, so the artwork is shown whole over a backdrop
// made from the same image instead of being cropped into the 16:9 frame.
//
// A tap resumes at the saved position. It used to start from 0:00 while the card claimed the episode was half heard.
import type { NowPlayingTrack } from "../player/PlayerContext";
import { usePlayerStatus } from "../player/PlayerContext";
import { nowPlayingStateFor } from "../player/nowPlaying";
import { Rail, WideCard } from "../../ui";
import { formatTimeLeft } from "../../ui/formatTime";
import type { ContinueAudio } from "./api/progress";

export interface ContinueListeningProps {
  items: ContinueAudio[];
  onPlay: (track: NowPlayingTrack) => void;
}

export interface ContinueListeningCardProps {
  item: ContinueAudio;
  onPlay: (track: NowPlayingTrack) => void;
}

/** One wide audio card; shared by the Continue listening row and the combined Pick up row. */
export function ContinueListeningCard({ item, onPlay }: ContinueListeningCardProps) {
  const status = usePlayerStatus();
  return (
    <WideCard
      title={item.title}
      detail={item.subtitle || (item.kind === "podcasts" ? "Podcast" : "Audiobook")}
      timeLeft={formatTimeLeft(item.positionSeconds, item.durationSeconds)}
      artworkUrl={item.coverUrl}
      wholeArtwork
      progress={item.fraction > 0 ? item.fraction : undefined}
      nowPlaying={nowPlayingStateFor(status, { id: item.id, libraryId: item.libraryId })}
      onClick={() => {
        if (item.streamUrl === undefined) return;
        onPlay({
          id: item.id,
          libraryId: item.libraryId,
          title: item.title,
          subtitle: item.subtitle,
          coverUrl: item.coverUrl,
          streamUrl: item.streamUrl,
          startAt: item.positionSeconds,
        });
      }}
    />
  );
}

export function ContinueListening({ items, onPlay }: ContinueListeningProps) {
  return (
    <Rail label="Continue listening" variant="wide">
      {items.map((item) => (
        <ContinueListeningCard key={`${item.libraryId}/${item.id}`} item={item} onPlay={onPlay} />
      ))}
    </Rail>
  );
}
