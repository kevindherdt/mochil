// features/discover/DiscoverHero.tsx — Discover's full-bleed hero, built from the shared DetailHeader pieces.
// The item is whichever of reading/listening/watching was used most recently; pressing the round primary control
// resumes it where the detail page of the same media would (reader link, global audio player at the saved
// position, or the video player route). No worded button, no description, no back control.
import { DetailHeader, IconButton } from "../../ui";
import { clock } from "../library/videoResume";
import { displayTitle } from "../library/titles";
import type { ContinueAudio, ContinueVideo } from "./api/progress";
import {
  canResume,
  readingTimeLeft,
  timedTimeLeft,
  type ProgressEntry,
} from "./hero";

export interface DiscoverHeroProps {
  entry: ProgressEntry;
  onPlayAudio: (item: ContinueAudio) => void;
  onOpenVideo: (item: ContinueVideo) => void;
}

function readHref(entry: Extract<ProgressEntry, { kind: "reading" }>): string {
  const item = entry.item;
  const base =
    item.read_url !== undefined && item.read_url !== ""
      ? item.read_url
      : `/reader/${encodeURIComponent(item.library_id)}/${encodeURIComponent(item.id)}`;
  const returnTo = encodeURIComponent(`${window.location.pathname}${window.location.search}`);
  return `${base}${base.includes("?") ? "&" : "?"}return=${returnTo}`;
}

export function DiscoverHero({ entry, onPlayAudio, onOpenVideo }: DiscoverHeroProps) {
  if (entry.kind === "reading") {
    const item = entry.item;
    const title = displayTitle(item);
    const fraction = Math.max(0, Math.min(1, item.fraction));
    return (
      <DetailHeader
        showPoster={false}
        title={title}
        facts={[item.authors.join(", ") || "Unknown author", readingTimeLeft(fraction)]}
        posterUrl={item.cover_url}
        posterAlt={title}
        actions={
          <IconButton
            icon="read"
            variant="primary"
            size="primary"
            large
            href={readHref(entry)}
            label="Continue reading"
            progress={fraction > 0 ? fraction : undefined}
          />
        }
      />
    );
  }

  if (entry.kind === "listening") {
    const item = entry.item;
    const resumable = canResume(item.positionSeconds, item.durationSeconds);
    const left = timedTimeLeft(item.positionSeconds, item.durationSeconds);
    const kindLabel = item.kind === "podcasts" ? "Podcast" : "Audiobook";
    return (
      <DetailHeader
        showPoster={false}
        title={item.title}
        facts={[item.subtitle || kindLabel, left].filter((fact): fact is string => fact !== undefined && fact !== "")}
        posterUrl={item.coverUrl}
        posterAlt={item.title}
        posterRatio="1x1"
        actions={
          <IconButton
            icon="audiobook"
            variant="primary"
            size="primary"
            large
            label={resumable ? `Resume at ${clock(item.positionSeconds)}` : "Play"}
            progress={resumable && item.fraction > 0 ? item.fraction : undefined}
            disabled={item.streamUrl === undefined}
            onClick={() => onPlayAudio(item)}
          />
        }
      />
    );
  }

  const item = entry.item;
  const resumable = canResume(item.positionSeconds, item.durationSeconds);
  const left = timedTimeLeft(item.positionSeconds, item.durationSeconds);
  const episodeLine = [item.episodeCode, item.episodeTitle].filter((part) => part !== "").join(" · ");
  return (
    <DetailHeader
      showPoster={false}
      title={item.title}
      facts={[episodeLine, left].filter((fact): fact is string => fact !== undefined && fact !== "")}
      backdropUrl={item.backdropUrl}
      posterUrl={item.coverUrl}
      posterAlt={item.title}
      actions={
        <IconButton
          icon="play"
          variant="primary"
          size="primary"
          large
          label={resumable ? `Resume at ${clock(item.positionSeconds)}` : "Play"}
          progress={resumable && item.fraction > 0 ? item.fraction : undefined}
          onClick={() => onOpenVideo(item)}
        />
      }
    />
  );
}
