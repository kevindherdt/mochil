// formatTime — "m:ss" for a playback position/duration, shared by MiniPlayerBar and PlaybackControls so the two
// players can never disagree about what "1:32" means.
export function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "0:00";
  const minutes = Math.floor(seconds / 60);
  const rest = Math.floor(seconds % 60);
  return `${minutes}:${rest.toString().padStart(2, "0")}`;
}

/** The one time-left format everywhere: "24 min left", "1 h 52 min left", and "<1 min left" under a minute.
    A clock ("47:12") is the wrong unit there: it reads as a position, and nobody plans an evening in m:ss. */
export function formatRemaining(seconds: number): string | undefined {
  if (!Number.isFinite(seconds) || seconds < 0) return undefined;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 1) return "<1 min left";
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  if (hours === 0) return `${rest} min left`;
  return rest === 0 ? `${hours} h left` : `${hours} h ${rest} min left`;
}

/** How much is left of a position/duration pair; unknown durations have no honest answer. */
export function formatTimeLeft(positionSeconds: number, durationSeconds: number): string | undefined {
  if (!Number.isFinite(durationSeconds) || durationSeconds <= 0) return undefined;
  return formatRemaining(Math.max(0, durationSeconds - Math.max(0, positionSeconds)));
}
