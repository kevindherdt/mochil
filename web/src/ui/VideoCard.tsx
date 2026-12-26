// VideoCard — shared by Movies and TV (shelf-card parity). Artwork (2:3, radius 12, soft shadow) is the card;
// title below at 15/600 on one line, one muted metadata line at 13. No pill: the format label sits quietly on the
// artwork and reading/watching progress is a slim bar flush with its bottom edge.
import { IconButton } from "./IconButton";
import { CoverImage } from "./CoverImage";
import { MediaCard } from "./MediaCard";

export interface VideoCardProps {
  title: string;
  /** e.g. "Movie · Sci-Fi" or "TV Series · 1 Season". */
  meta: string;
  coverUrl: string;
  /** e.g. "4K HDR" or "4K HDR · Direct Play" — read from the real item, never invented. */
  formatLabel?: string;
  progress?: number;
  saved?: boolean;
  onToggleSave?: () => void;
  onClick?: () => void;
}

export function VideoCard({ title, meta, coverUrl, formatLabel, progress, saved, onToggleSave, onClick }: VideoCardProps) {
  return (
    <MediaCard
      interactiveDescendants
      onClick={onClick}
      title={title}
      subtitle={meta}
      artwork={
        <CoverImage
          src={coverUrl}
          alt=""
          ratio="2x3"
          radius="12"
          fallbackTitle={title}
          formatLabel={formatLabel}
          progress={progress}
          topRight={
            onToggleSave && (
              <IconButton
                icon="bookmark"
                label={saved ? "Remove bookmark" : "Save bookmark"}
                filled={saved}
                pressed={saved}
                size="inline"
                onClick={() => onToggleSave()}
              />
            )
          }
        />
      }
    />
  );
}
