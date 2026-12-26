// NowPlayingBadge — the interactive badge drawn on an audio item's artwork when that item is the player's current
// track. Shared by MusicCard, BookCard and MediaList so a playing podcast episode, audiobook file or music track
// reads the same wherever it appears. It uses the shared IconButton: 44px hit area, accessible name and a tooltip
// on hover and keyboard focus; the click toggles play/pause without opening the item.
import { IconButton } from "./IconButton";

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
  const action = `${isPlaying ? "Pause" : "Play"} ${title}`;
  return (
    <IconButton
      icon={isPlaying ? "pause" : "play"}
      label={action}
      tooltip={action}
      variant="primary"
      size="inline"
      compact
      pressed={isPlaying}
      onClick={onTogglePlay}
    />
  );
}
