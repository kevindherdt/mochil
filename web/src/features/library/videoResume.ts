// features/library/videoResume.ts — the one rule for "where would playback start", shared by the film/episode
// detail screen and the show header so the primary button, the restart control and the facts line cannot
// disagree about whether an item is resumable.
import { formatTimeLeft } from "../../ui/formatTime";

export const RESUME_THRESHOLD_S = 5;
export const RESUME_END_GUARD_S = 10;

export interface ResumeSource {
  progress?: { position_seconds: number; duration_seconds: number; finished?: boolean | undefined } | undefined;
  duration_seconds?: number | undefined;
}

/** Where playback would start. Mirrors the player's own rule, so the button and the player cannot disagree about
 *  whether this is a resume or a fresh start. */
export function resumeAt(item: ResumeSource): number {
  const position = item.progress?.position_seconds ?? 0;
  const duration = item.progress?.duration_seconds ?? item.duration_seconds ?? 0;
  if (position <= RESUME_THRESHOLD_S) return 0;
  if (duration > 0 && position >= duration - RESUME_END_GUARD_S) return 0;
  return position;
}

/** h:mm:ss when there are hours, m:ss otherwise. */
export function clock(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (value: number) => String(value).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
}

export function resumeLabel(item: ResumeSource): string {
  const at = resumeAt(item);
  return at > 0 ? `Resume at ${clock(at)}` : "Play";
}

export function durationSeconds(item: ResumeSource): number {
  return item.progress?.duration_seconds ?? item.duration_seconds ?? 0;
}

export function progressFraction(item: ResumeSource): number {
  const duration = durationSeconds(item);
  return duration > 0 ? Math.min(1, Math.max(0, (item.progress?.position_seconds ?? 0) / duration)) : 0;
}

/** "24 min left" when there is unfinished progress to resume; undefined otherwise. */
export function timeLeftLabel(item: ResumeSource): string | undefined {
  const position = item.progress?.position_seconds ?? 0;
  const duration = durationSeconds(item);
  if (position <= RESUME_THRESHOLD_S || item.progress?.finished === true || duration <= position) return undefined;
  return formatTimeLeft(position, duration);
}
