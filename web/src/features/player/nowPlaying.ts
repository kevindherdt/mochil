// features/player/nowPlaying.ts — maps the player's lightweight status context onto the optional prop a card/row
// takes. Matching both id and libraryId keeps an episode in one library from lighting up an unrelated item that
// happens to share an id (podcast and audiobook ids are only unique within their own library).
import type { NowPlayingCardState } from "../../ui/NowPlayingBadge";
import type { NowPlayingStatus } from "./PlayerContext";

export function nowPlayingStateFor(
  status: NowPlayingStatus,
  item: { id: string; libraryId: string | undefined },
): NowPlayingCardState | undefined {
  if (status.track === undefined || item.libraryId === undefined) return undefined;
  if (status.track.id !== item.id || status.track.libraryId !== item.libraryId) return undefined;
  return { isPlaying: status.isPlaying, onTogglePlay: status.togglePlay };
}
