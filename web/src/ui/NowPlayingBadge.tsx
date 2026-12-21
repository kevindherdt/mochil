// NowPlayingBadge — the interactive badge drawn on an audio item's artwork when that item is the player's current
// track. Shared by MusicCard, BookCard and MediaList so a playing podcast episode, audiobook file or music track
// reads the same wherever it appears. It is a real <button>: cards that can contain interactive descendants use
// `div[role="button"]` (BookCard), while MusicCard/MediaList keep their original <button> and render the badge as a
// sibling overlay, so the click toggles play/pause without opening the item.
import { Play } from "lucide-react";
import styles from "./NowPlayingBadge.module.css";

/** What a card/row needs to render the badge for its own item — omitted when the item is not the current track. */
export interface NowPlayingCardState {
  isPlaying: boolean;
  onTogglePlay: () => void;
}

export interface NowPlayingBadgeProps extends NowPlayingCardState {
  /** The item's title, used in the accessible name: "Pause <title>" / "Play <title>". */
  title: string;
}

export function NowPlayingBadge({ title, isPlaying, onTogglePlay }: NowPlayingBadgeProps) {
  return (
    <button
      type="button"
      className={styles.badge}
      aria-label={`${isPlaying ? "Pause" : "Play"} ${title}`}
      aria-pressed={isPlaying}
      onClick={(event) => {
        // The badge sits inside the card's click target; toggling playback must not also open the item.
        event.stopPropagation();
        onTogglePlay();
      }}
    >
      {isPlaying ? (
        <span className={styles.bars} aria-hidden="true">
          <span className={styles.bar} />
          <span className={styles.bar} />
          <span className={styles.bar} />
        </span>
      ) : (
        <Play size={12} fill="currentColor" aria-hidden="true" />
      )}
    </button>
  );
}
