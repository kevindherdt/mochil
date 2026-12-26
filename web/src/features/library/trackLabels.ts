// features/library/trackLabels.ts — the one track-label rule shared by the player's in-page Audio/Subtitles menus
// and the detail screen's pre-play selectors, so both surfaces name the same stream identically.
//
// Kept out of VideoPlayback.tsx on purpose: the detail screen is not a lazy route, and importing the player
// module there would drag hls.js and the player chrome into the entry chunk (scripts/check-bundle-budget.mjs).
import type { MediaTrack } from "./api/mediaDetail";

/** title → language (upper-case) → "Track N". */
export function trackLabel(track: MediaTrack, fallback: string): string {
  if (track.title !== undefined && track.title !== "") return track.title;
  if (track.language !== undefined && track.language !== "") return track.language.toUpperCase();
  return fallback;
}

export interface TrackMenuItem {
  id: string;
  label: string;
}

/** Audio choices: one per stream, keyed by its stream index. */
export function audioMenuItems(tracks: MediaTrack[]): TrackMenuItem[] {
  return tracks.map((track) => ({ id: String(track.index), label: trackLabel(track, `Track ${track.index}`) }));
}

/** Subtitle choices: Off plus every stream. Image tracks say so — they are selected instantly but their first
 *  caption appears once the server has finished decoding it. `off` is the id for no subtitles. */
export function subtitleMenuItems(tracks: MediaTrack[]): TrackMenuItem[] {
  return [
    { id: "off", label: "Off" },
    ...tracks.map((track) => ({
      id: String(track.index),
      label:
        track.text === true
          ? trackLabel(track, `Track ${track.index}`)
          : `${trackLabel(track, `Track ${track.index}`)} (image)`,
    })),
  ];
}
