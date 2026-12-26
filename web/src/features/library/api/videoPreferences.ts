// features/library/api/videoPreferences.ts — remembering a track pick for one show or film.
// The server resolves the language from what we send and, on the account's first pick of a kind, also makes it
// that account's default. Callers deliberately swallow a failure: a pick is a convenience and must never disturb
// playback.
import { request } from "../../../lib/http";
import type { MediaTrack } from "./mediaDetail";

export type TrackPreferenceKind = "audio" | "subtitle";

/** The language value stored for a track: its language code, or its title when it has no language. */
export function trackPreferenceValue(track: MediaTrack): string | undefined {
  const value = track.language?.trim() || track.title?.trim();
  return value === undefined || value === "" ? undefined : value;
}

/** The show or film key used by /api/video-preferences; the server sends it on the detail answer. */
export function videoPreferenceKey(item: {
  id: string;
  show?: string | undefined;
  preference_key?: string | undefined;
}): string {
  if (item.preference_key !== undefined && item.preference_key !== "") return item.preference_key;
  if (item.show !== undefined && item.show !== "") return item.show;
  return item.id;
}

/** Saves one picked language (or "off") for this show or film. */
export function saveTrackPreference(
  libraryId: string,
  subject: string,
  kind: TrackPreferenceKind,
  value: string,
): Promise<void> {
  const params = new URLSearchParams({ library: libraryId, show: subject });
  const body = kind === "audio" ? { audio_language: value } : { subtitle_language: value };
  return request<void>(`/api/video-preferences?${params.toString()}`, { method: "PUT", body });
}
