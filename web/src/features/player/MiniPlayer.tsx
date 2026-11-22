// features/player/MiniPlayer.tsx — wires the global player into the shell's `player` slot (plan §5.6: shell
// slots, not per-screen state). Presentation lives in ui/MiniPlayerBar.tsx (law L2: a feature component may not
// own a CSS module); this file only knows what state to read and where "open" navigates to.
import { useNavigate } from "@tanstack/react-router";
import { MiniPlayerBar } from "../../ui";
import { usePlayer } from "./PlayerContext";

export function MiniPlayer() {
  const player = usePlayer();
  const navigate = useNavigate();

  if (player.track === undefined) return null;
  const { track } = player;
  const fraction = player.duration > 0 ? player.position / player.duration : 0;

  return (
    <MiniPlayerBar
      title={track.title}
      subtitle={track.subtitle}
      coverUrl={track.coverUrl}
      fraction={fraction}
      isPlaying={player.isPlaying}
      onOpen={() => void navigate({ to: "/library/audio/$libraryId/$itemId", params: { libraryId: track.libraryId, itemId: track.id } })}
      onTogglePlay={player.togglePlay}
      onStop={player.stop}
    />
  );
}
