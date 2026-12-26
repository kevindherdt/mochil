// features/discover/hero.ts — the pure selection rules behind Discover's hero and its unified progress row.
//
// Kevin, 24 Dec 2026: the page opens on the single item used most recently across reading, listening and watching,
// and when all three progress sources carry a last-used time the rows merge into one "Pick up where you left off"
// rail ordered by that time. When any source lacks the timestamp we keep the separate rows rather than inventing an
// order between media.
import type { ReadingItem } from "./api/reading";
import type { ContinueAudio, ContinueVideo } from "./api/progress";
import { formatTimeLeft } from "../../ui/formatTime";

export type ProgressEntry =
  | { kind: "reading"; item: ReadingItem; updatedAt: number | undefined }
  | { kind: "listening"; item: ContinueAudio; updatedAt: number | undefined }
  | { kind: "watching"; item: ContinueVideo; updatedAt: number | undefined };

// /api/reading stamps Unix milliseconds (reading.Position.UpdatedAt) while the audio/video progress stores stamp
// Unix seconds. Real epoch-millisecond values are scaled down so a fresh read cannot outrank every listen or
// watch; small non-epoch ticks (contract fixtures, tests) stay directly comparable.
function lastUsedTime(kind: ProgressEntry["kind"], updatedAt: number): number {
  return kind === "reading" && updatedAt > 1e11 ? updatedAt / 1000 : updatedAt;
}

function hasTimestamp(entry: ProgressEntry): entry is ProgressEntry & { updatedAt: number } {
  return entry.updatedAt !== undefined && Number.isFinite(entry.updatedAt);
}

function progressEntries(
  reading: ReadingItem[] | undefined,
  listening: ContinueAudio[] | undefined,
  watching: ContinueVideo[] | undefined,
): ProgressEntry[] {
  return [
    ...(reading ?? []).map((item): ProgressEntry => ({ kind: "reading", item, updatedAt: item.updated_at })),
    ...(listening ?? []).map((item): ProgressEntry => ({ kind: "listening", item, updatedAt: item.updatedAt })),
    ...(watching ?? []).map((item): ProgressEntry => ({ kind: "watching", item, updatedAt: item.updatedAt })),
  ];
}

/** The most recently used item across the loaded progress lists, or undefined when nothing is in progress. */
export function pickHero(
  reading: ReadingItem[] | undefined,
  listening: ContinueAudio[] | undefined,
  watching: ContinueVideo[] | undefined,
): ProgressEntry | undefined {
  const entries = progressEntries(reading, listening, watching);
  if (entries.length === 0) return undefined;
  const timed = entries.filter(hasTimestamp);
  const pool = timed.length > 0 ? timed : entries;
  // Stable sort: ties keep reading → listening → watching order.
  return [...pool].sort(
    (left, right) =>
      lastUsedTime(right.kind, right.updatedAt ?? 0) - lastUsedTime(left.kind, left.updatedAt ?? 0),
  )[0];
}

/**
 * One combined row sorted newest-first when all three sources returned items and every item carries a last-used
 * time; undefined means the screen should keep the separate progress rows instead.
 */
export function combinedProgress(
  reading: ReadingItem[] | undefined,
  listening: ContinueAudio[] | undefined,
  watching: ContinueVideo[] | undefined,
): ProgressEntry[] | undefined {
  if (reading === undefined || listening === undefined || watching === undefined) return undefined;
  if (reading.length === 0 || listening.length === 0 || watching.length === 0) return undefined;
  const entries = progressEntries(reading, listening, watching);
  if (!entries.every(hasTimestamp)) return undefined;
  return [...entries].sort(
    (left, right) =>
      lastUsedTime(right.kind, right.updatedAt ?? 0) - lastUsedTime(left.kind, left.updatedAt ?? 0),
  );
}

/** Books report what is left as a percentage; audio and video as time left. */
export function readingTimeLeft(fraction: number): string {
  const clamped = Math.max(0, Math.min(1, fraction));
  return `${Math.max(0, Math.round((1 - clamped) * 100))}% left`;
}

export function timedTimeLeft(positionSeconds: number, durationSeconds: number): string | undefined {
  return formatTimeLeft(positionSeconds, durationSeconds);
}

/** Mirrors the detail pages' resume guard: a saved position near the start or the end is not a resume. */
export function canResume(positionSeconds: number, durationSeconds: number): boolean {
  if (!Number.isFinite(positionSeconds) || positionSeconds <= 5) return false;
  return durationSeconds <= 0 || positionSeconds < durationSeconds - 10;
}
