// ContinueWatchingCard — the landscape 16:9 card for Discover's Continue watching rail.
//
// A book card labelled "Video" could not show what a half-watched video needs: the backdrop, which episode it
// is, how much is left and how far along it is. This adapts a ContinueVideo onto the shared WideCard (16:9
// CoverImage + slim progress bar flush with the bottom edge) rather than owning a stylesheet, per law L2.
import { WideCard } from "../../ui";
import { formatTimeLeft } from "../../ui/formatTime";
import type { ContinueVideo } from "./api/progress";

export interface ContinueWatchingCardProps {
  item: ContinueVideo;
  onClick?: () => void;
}

export function ContinueWatchingCard({ item, onClick }: ContinueWatchingCardProps) {
  const artworkUrl = item.backdropUrl !== "" ? item.backdropUrl : item.coverUrl;
  const episodeLine =
    [item.episodeCode, item.episodeTitle].filter((part) => part !== "").join(" · ") || item.subtitle;
  const timeLeft = formatTimeLeft(item.positionSeconds, item.durationSeconds);
  const fraction = Math.min(1, Math.max(0, item.fraction));
  // Unknown duration has no meaningful fraction; showing a 0% bar would claim it is at the start.
  const progress = item.durationSeconds > 0 ? fraction : undefined;

  return (
    <WideCard
      title={item.title}
      detail={episodeLine}
      timeLeft={timeLeft}
      artworkUrl={artworkUrl}
      progress={progress}
      onClick={onClick}
    />
  );
}
