// BookCard — shared by books, audiobooks, light novels and Storyteller (shelf-card parity). Cover (2:3, radius
// 12) → title → author. No tag pill: Kevin's ruling (22 Nov 2026) is that a card's *kind* is an icon on the
// artwork, not a line of text under the author — "just a book icon on the cover to reduce text clutter". That
// supersedes ui-overhaul-plan.md's "cover → title → author → one pill" for this card family; the mock-ups'
// `Narrated / Whispersync` / `Light Novel` pills are gone.
// Reading state stays per Kevin's ruling: a thin accent bar while in progress, a small green check when finished.
import type { ComponentType } from "react";
import { Bookmark, Headphones } from "lucide-react";
import { CoverImage } from "./CoverImage";
import { NowPlayingBadge, type NowPlayingCardState } from "./NowPlayingBadge";
import coverStyles from "./CoverImage.module.css";
import styles from "./BookCard.module.css";

export interface BookCardProps {
  title: string;
  author: string;
  coverUrl: string;
  /** The kind glyph on the artwork, e.g. BookOpen / Headphones / BookImage. */
  kindIcon?: ComponentType<{ size?: number }> | undefined;
  /** Series position, rendered as a small "Vol. N" plate (top-right, alongside the bookmark). */
  seriesIndex?: number | undefined;
  /** 0–1 reading progress. Omit (or pass `finished`) when there's nothing to show. */
  progress?: number | undefined;
  finished?: boolean | undefined;
  /** A short label printed on the artwork: "1080p" for a film, "FLAC" for a track. It replaces the progress
      strip while it's set, the same rule CoverImage already applies for MusicCard. */
  formatLabel?: string | undefined;
  /** Audio edition exists (narrated/Whispersync) — shown as a small headphones badge, top-right. */
  hasAudio?: boolean;
  saved?: boolean;
  onToggleSave?: () => void;
  /** Present only while this item is the player's current track; draws the interactive badge on the artwork. */
  nowPlaying?: NowPlayingCardState | undefined;
  onClick?: () => void;
}

/** Card shape not covered by any of the four families: a real anchor-free click target that is still a button, but
    with no interactive descendants. `div role="button"` lets the bookmark be a genuine child control — the card
    previously wrapped a <button> inside a <button>, which is invalid HTML: browsers silently unnest it, so the
    save control sat outside the card in the DOM and the whole grid parsed differently than it was written. */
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
    <div
      role="button"
      tabIndex={0}
      className={styles.card}
      onClick={onClick}
      onKeyDown={(event) => {
        // Only the card itself answers Enter/Space — a key pressed inside the bookmark must not also open the book.
        if (event.target !== event.currentTarget) return;
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          onClick?.();
        }
      }}
    >
      <CoverImage
        src={coverUrl}
        alt=""
        ratio="2x3"
        radius="12"
        kindIcon={kindIcon}
        progress={finished ? undefined : progress}
        finished={finished}
        formatLabel={formatLabel}
        topRight={
          <>
            {seriesIndex !== undefined && <span className={coverStyles.badge}>Vol. {seriesIndex}</span>}
            {hasAudio && <Headphones size={13} color="var(--color-text)" />}
            {onToggleSave && (
              <button
                type="button"
                className={styles.save}
                onClick={(event) => {
                  event.stopPropagation();
                  onToggleSave();
                }}
                aria-label={saved ? "Remove bookmark" : "Save"}
                aria-pressed={saved}
              >
                <Bookmark size={15} fill={saved ? "currentColor" : "none"} />
              </button>
            )}
          </>
        }
        bottomRight={
          nowPlaying && (
            <NowPlayingBadge title={title} isPlaying={nowPlaying.isPlaying} onTogglePlay={nowPlaying.onTogglePlay} />
          )
        }
      />
      <div className={styles.textBlock}>
        <p className={styles.title}>{title}</p>
        <p className={styles.author}>{author}</p>
      </div>
    </div>
  );
}
