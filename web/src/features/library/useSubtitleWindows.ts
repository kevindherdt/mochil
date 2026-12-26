// features/library/useSubtitleWindows.ts — loads a remote subtitle one aligned window at a time and adds the cues to
// the chosen TextTrack. The server streams each window as ffmpeg produces it; this hook keeps one request in flight,
// drops stale requests on a seek, and keeps the loading/error state tied to the window at the playhead.
import { useEffect, useRef, useState, type RefObject } from "react";
import { subtitleWindowUrl } from "./api/subtitles";
import {
  SUBTITLE_AHEAD_SECONDS,
  SUBTITLE_AUTO_RETRY_MS,
  SUBTITLE_WINDOW_SECONDS,
  createVttParser,
  subtitleWindowAt,
  subtitleWindowFor,
} from "./subtitleWindows";

type SubtitleWindowStatus = "idle" | "loading" | "error";

interface UseSubtitleWindowsOptions {
  enabled: boolean;
  libraryId: string;
  itemId: string;
  trackIndex: number | undefined;
  sourceId: string | undefined;
  position: number;
  duration: number;
  videoRef: RefObject<HTMLVideoElement | null>;
}

export interface SubtitleWindowController {
  status: SubtitleWindowStatus;
  cueVersion: number;
  retry: () => void;
}

interface InFlightWindow {
  start: number;
  controller: AbortController;
}

interface SessionWindows {
  session: string;
  values: Set<number>;
}

const NO_WINDOWS: ReadonlySet<number> = new Set();

function windowStartAt(positionSeconds: number): number {
  return subtitleWindowAt(positionSeconds).start;
}

function findTextTrack(video: HTMLVideoElement | null, trackIndex: number): TextTrack | undefined {
  if (video === null) return undefined;
  const tracks = video.textTracks;
  if (tracks === undefined || tracks === null) return undefined;
  for (let index = 0; index < tracks.length; index += 1) {
    const track = tracks[index];
    if (track?.id === String(trackIndex)) return track;
  }
  return undefined;
}

function clearTrackCues(video: HTMLVideoElement | null, trackIndex: number): void {
  const track = findTextTrack(video, trackIndex);
  const cues = track?.cues;
  if (track === undefined || cues === undefined || cues === null) return;
  const existing: TextTrackCue[] = [];
  for (let index = 0; index < cues.length; index += 1) {
    const cue = cues[index];
    if (cue !== undefined && cue !== null) existing.push(cue);
  }
  for (const cue of existing) {
    try {
      track.removeCue(cue as VTTCue);
    } catch {
      // The element may already be torn down; there is nothing left to clear.
    }
  }
}

function addParsedCue(
  video: HTMLVideoElement | null,
  trackIndex: number,
  cue: { start: number; end: number; text: string },
  addedKeys: Set<string>,
): boolean {
  const key = `${cue.start.toFixed(3)}|${cue.end.toFixed(3)}|${cue.text}`;
  if (addedKeys.has(key)) return false;
  const track = findTextTrack(video, trackIndex);
  if (track === undefined) return false;
  if (typeof VTTCue !== "function") return false;
  const vttCue = new VTTCue(cue.start, cue.end, cue.text);
  try {
    track.addCue(vttCue);
  } catch {
    return false;
  }
  addedKeys.add(key);
  try {
    track.dispatchEvent(new Event("cuechange"));
  } catch {
    // A track implementation without dispatchEvent still renders cues through the video element.
  }
  return true;
}

export function useSubtitleWindows({
  enabled,
  libraryId,
  itemId,
  trackIndex,
  sourceId,
  position,
  duration,
  videoRef,
}: UseSubtitleWindowsOptions): SubtitleWindowController {
  const [loadedState, setLoadedState] = useState<SessionWindows>({ session: "", values: new Set() });
  const [failedState, setFailedState] = useState<SessionWindows>({ session: "", values: new Set() });
  const [cueVersion, setCueVersion] = useState(0);
  const [pumpVersion, setPumpVersion] = useState(0);
  const sessionRef = useRef(0);
  const loadedRef = useRef<Set<number>>(new Set());
  const attemptsRef = useRef<Map<number, number>>(new Map());
  const failedRef = useRef<Set<number>>(new Set());
  const retryTimersRef = useRef<Map<number, number>>(new Map());
  const addedKeysRef = useRef<Set<string>>(new Set());
  const inFlightRef = useRef<InFlightWindow | undefined>(undefined);

  const sessionKey = `${libraryId}\u0000${itemId}\u0000${trackIndex ?? ""}\u0000${sourceId ?? ""}`;
  const loadedWindows = loadedState.session === sessionKey ? loadedState.values : NO_WINDOWS;
  const failedWindows = failedState.session === sessionKey ? failedState.values : NO_WINDOWS;
  const currentStart = windowStartAt(position);
  const status: SubtitleWindowStatus =
    !enabled || trackIndex === undefined
      ? "idle"
      : loadedWindows.has(currentStart)
        ? "idle"
        : failedWindows.has(currentStart)
          ? "error"
          : "loading";

  // A track, version or item change starts a fresh session: drop anything in flight, forget which windows were
  // loaded, and clear cues from the track being (re)loaded. Manual retry keeps this session and its lines.
  useEffect(() => {
    sessionRef.current += 1;
    const timers = retryTimersRef.current;
    const active = inFlightRef.current;
    inFlightRef.current = undefined;
    active?.controller.abort();
    for (const timer of timers.values()) window.clearTimeout(timer);
    timers.clear();
    loadedRef.current = new Set();
    attemptsRef.current = new Map();
    failedRef.current = new Set();
    addedKeysRef.current = new Set();
    if (enabled && trackIndex !== undefined) clearTrackCues(videoRef.current, trackIndex);
    return () => {
      sessionRef.current += 1;
      const pending = inFlightRef.current;
      inFlightRef.current = undefined;
      pending?.controller.abort();
      for (const timer of timers.values()) window.clearTimeout(timer);
      timers.clear();
    };
  }, [sessionKey, enabled, trackIndex, libraryId, itemId, sourceId, videoRef]);

  // One request at a time: load the playhead's window first, then the next window once the playhead is within the
  // small lead of its end. Paused or playing, that is the only look-ahead — never a chain of later windows.
  useEffect(() => {
    if (!enabled || trackIndex === undefined) return;
    const session = sessionRef.current;
    const currentLoaded = loadedRef.current.has(currentStart);
    const currentFailed = failedRef.current.has(currentStart);

    let target: number | undefined;
    if (!currentLoaded && !currentFailed && !retryTimersRef.current.has(currentStart)) {
      target = currentStart;
    } else if (position >= currentStart + SUBTITLE_WINDOW_SECONDS - SUBTITLE_AHEAD_SECONDS) {
      const next = currentStart + SUBTITLE_WINDOW_SECONDS;
      const validNext = duration <= 0 || next < duration;
      if (
        validNext &&
        !loadedRef.current.has(next) &&
        !failedRef.current.has(next) &&
        !retryTimersRef.current.has(next)
      ) {
        target = next;
      }
    }

    const active = inFlightRef.current;
    if (active !== undefined && active.start !== target) {
      inFlightRef.current = undefined;
      active.controller.abort();
    }
    if (target === undefined) return;
    if (inFlightRef.current?.start === target) return;

    const start = target;
    const controller = new AbortController();
    const request: InFlightWindow = { start, controller };
    inFlightRef.current = request;
    const url = subtitleWindowUrl(libraryId, itemId, trackIndex, sourceId, subtitleWindowFor(start));

    const handleFailure = (failedStart: number) => {
      if (session !== sessionRef.current) return;
      const attempts = (attemptsRef.current.get(failedStart) ?? 0) + 1;
      attemptsRef.current.set(failedStart, attempts);
      if (attempts < 2) {
        const existing = retryTimersRef.current.get(failedStart);
        if (existing !== undefined) window.clearTimeout(existing);
        const timer = window.setTimeout(() => {
          retryTimersRef.current.delete(failedStart);
          if (session === sessionRef.current) setPumpVersion((value) => value + 1);
        }, SUBTITLE_AUTO_RETRY_MS);
        retryTimersRef.current.set(failedStart, timer);
      } else {
        failedRef.current.add(failedStart);
        setFailedState((previous) => {
          if (previous.session === sessionKey) {
            if (previous.values.has(failedStart)) return previous;
            const values = new Set(previous.values);
            values.add(failedStart);
            return { session: sessionKey, values };
          }
          return { session: sessionKey, values: new Set([failedStart]) };
        });
      }
      setPumpVersion((value) => value + 1);
    };

    const run = async () => {
      try {
        const response = await fetch(url, { credentials: "same-origin", signal: controller.signal });
        if (session !== sessionRef.current || controller.signal.aborted) return;
        if (!response.ok) throw new Error(`subtitle window failed: ${response.status}`);
        const parser = createVttParser((cue) => {
          if (session !== sessionRef.current || controller.signal.aborted) return;
          if (addParsedCue(videoRef.current, trackIndex, cue, addedKeysRef.current)) {
            setCueVersion((value) => value + 1);
          }
        });
        const body = response.body;
        if (body !== null && typeof body.getReader === "function") {
          const reader = body.getReader();
          const decoder = new TextDecoder();
          for (;;) {
            const { done, value } = await reader.read();
            if (session !== sessionRef.current || controller.signal.aborted) {
              void reader.cancel().catch(() => {});
              return;
            }
            if (done) break;
            if (value !== undefined) parser.push(decoder.decode(value, { stream: true }));
          }
          parser.push(decoder.decode());
        } else {
          const text = await response.text();
          if (session !== sessionRef.current || controller.signal.aborted) return;
          parser.push(text);
        }
        parser.end();
        if (session !== sessionRef.current || controller.signal.aborted) return;
        if (!parser.sawHeader) throw new Error("subtitle window returned no WebVTT");
        loadedRef.current.add(start);
        failedRef.current.delete(start);
        attemptsRef.current.delete(start);
        setLoadedState((previous) => {
          if (previous.session === sessionKey) {
            if (previous.values.has(start)) return previous;
            const values = new Set(previous.values);
            values.add(start);
            return { session: sessionKey, values };
          }
          return { session: sessionKey, values: new Set([start]) };
        });
        setFailedState((previous) => {
          if (previous.session !== sessionKey || !previous.values.has(start)) return previous;
          const values = new Set(previous.values);
          values.delete(start);
          return { session: sessionKey, values };
        });
      } catch {
        if (session !== sessionRef.current || controller.signal.aborted) return;
        handleFailure(start);
      } finally {
        if (inFlightRef.current === request) inFlightRef.current = undefined;
        if (session === sessionRef.current) setPumpVersion((value) => value + 1);
      }
    };
    void run();
  }, [
    enabled,
    libraryId,
    itemId,
    trackIndex,
    sourceId,
    position,
    duration,
    pumpVersion,
    loadedState,
    failedState,
    sessionKey,
    currentStart,
    videoRef,
  ]);

  const retry = () => {
    if (!enabled || trackIndex === undefined) return;
    const start = windowStartAt(position);
    failedRef.current.delete(start);
    attemptsRef.current.delete(start);
    const timer = retryTimersRef.current.get(start);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      retryTimersRef.current.delete(start);
    }
    setFailedState((previous) => {
      if (previous.session !== sessionKey || !previous.values.has(start)) return previous;
      const values = new Set(previous.values);
      values.delete(start);
      return { session: sessionKey, values };
    });
    const active = inFlightRef.current;
    if (active !== undefined && active.start !== start) {
      inFlightRef.current = undefined;
      active.controller.abort();
    }
    setPumpVersion((value) => value + 1);
  };

  return { status, cueVersion, retry };
}
