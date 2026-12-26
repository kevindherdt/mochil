// BookCard — shared by books, audiobooks, light novels and Storyteller (shelf-card parity). Artwork (2:3, radius
// 12, soft shadow) is the card; title below in the UI face at 15/600 on one line, author at 13 muted. The boxed
// border/fill/padding card was retired 24 Dec 2026 ("artwork is the interface, boxes and pills are not").
// Reading state stays per Kevin's ruling: a slim accent bar flush with the artwork's bottom edge while in
// progress, a small green check when finished.
import type { IconName } from "./icons";
import { Icon } from "./icons";
import { CoverImage } from "./CoverImage";
import { MediaCard } from "./MediaCard";
import { NowPlayingBadge, type NowPlayingCardState } from "./NowPlayingBadge";
import { IconButton } from "./IconButton";
import coverStyles from "./CoverImage.module.css";

export interface BookCardProps {
  title: string;
  author: string;
  coverUrl: string;
  /** The kind glyph on the artwork, e.g. "book" / "audiobook" / "comics". Mixed rows pass it; single-kind
      shelves leave it out. */
  kindIcon?: IconName | undefined;
  /** Series position, rendered as a quiet "Vol. N" plate (top-right, alongside the bookmark). */
  seriesIndex?: number | undefined;
  /** 0–1 reading progress. Omit (or pass `finished`) when there's nothing to show. */
  progress?: number | undefined;
  finished?: boolean | undefined;
  /** A short label printed on the artwork: "4K HDR" for a film, etc. */
  formatLabel?: string | undefined;
  /** Audio edition exists (narrated/Whispersync) — shown as a small headphones badge, top-right. */
  hasAudio?: boolean;
  saved?: boolean;
  onToggleSave?: () => void;
  /** Present only while this item is the player's current track; draws the interactive badge on the artwork. */
  nowPlaying?: NowPlayingCardState | undefined;
  onClick?: () => void;
}

export function BookCard({
  title,
  author,
  coverUrl,
  kindIcon,
  seriesIndex,
  progress,
  finished,
  formatLabel,
  hasAudio,
  saved,
  onToggleSave,
  nowPlaying,
  onClick,
}: BookCardProps) {
  return (
    <MediaCard
      interactiveDescendants
      onClick={onClick}
      title={title}
      subtitle={author}
      artwork={
        <CoverImage
          src={coverUrl}
          alt=""
          ratio="2x3"
          radius="12"
          fallbackTitle={title}
          kindIcon={kindIcon}
          progress={finished ? undefined : progress}
          finished={finished}
          formatLabel={formatLabel}
          topRight={
            <>
              {seriesIndex !== undefined && <span className={coverStyles.badge}>Vol. {seriesIndex}</span>}
              {hasAudio && <Icon name="audiobook" size="inline" />}
              {onToggleSave && (
                <IconButton
                  icon="bookmark"
                  label={saved ? "Remove bookmark" : "Save bookmark"}
                  filled={saved}
                  pressed={saved}
                  size="inline"
                  onClick={() => onToggleSave()}
                />
              )}
            </>
          }
          bottomRight={
            nowPlaying && (
              <NowPlayingBadge title={title} isPlaying={nowPlaying.isPlaying} onTogglePlay={nowPlaying.onTogglePlay} />
            )
          }
        />
      }
    />
  );
}
