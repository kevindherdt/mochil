// ContinueListening — the "Continue listening" rail on Discover, as resume rows rather than posters.
//
// Why rows (7 Dec 2026, Kevin: "for the continue listening do what u recommend"): the rail drew one 206×266 poster
// beside a page of empty space whenever a single episode was half heard — the usual case, since people listen to
// one thing at a time — and the podcast card carried no progress at all. What "continue" needs is what it is, how
// far along, and how long is left; a 60px thumbnail says that, and one row on a surface reads as finished, not stray.
//
// A tap resumes at the saved position. It used to start from 0:00 while the card claimed the episode was half heard.
import type { NowPlayingTrack } from "../player/PlayerContext";
import { usePlayerStatus } from "../player/PlayerContext";
import { nowPlayingStateFor } from "../player/nowPlaying";
import { MediaList } from "../../ui/MediaList";
import { formatRemaining } from "../../ui/formatTime";
import type { ContinueAudio } from "./api/progress";

export interface ContinueListeningProps {
  items: ContinueAudio[];
  onPlay: (track: NowPlayingTrack) => void;
}

export function ContinueListening({ items, onPlay }: ContinueListeningProps) {
  const status = usePlayerStatus();
  return (
    <MediaList
      tiles
      items={items.map((item) => ({
        id: `${item.libraryId}/${item.id}`,
        title: item.title,
        subtitle: item.subtitle || (item.kind === "podcasts" ? "Podcast" : "Audiobook"),
        coverUrl: item.coverUrl,
        // Podcast artwork is square; an audiobook cover is 2:3, and cropping either loses the name printed on it.
        square: item.kind === "podcasts",
        progress: item.fraction > 0 ? item.fraction : undefined,
        detail: item.durationSeconds > 0 ? formatRemaining(item.durationSeconds - item.positionSeconds) : undefined,
        nowPlaying: nowPlayingStateFor(status, { id: item.id, libraryId: item.libraryId }),
        onClick: () => {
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
        },
      }))}
    />
  );
}
