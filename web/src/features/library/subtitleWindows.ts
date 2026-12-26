// features/library/subtitleWindows.ts — fixed aligned subtitle windows for remote files and the streaming WebVTT
// parser the player uses instead of a <track src>. A remote file cannot be extracted whole: the server extracts one
// 60-second window at a time with `-ss`/`-copyts`, so the player asks for the window at the playhead and a little
// ahead, then adds the parsed cues to the chosen TextTrack.
export const SUBTITLE_WINDOW_SECONDS = 60;
/** A small lead: the next window is asked for once the playhead is this close to its end. */
export const SUBTITLE_AHEAD_SECONDS = 15;
/** A failed window is tried again once after this short wait before the error message offers Retry. */
export const SUBTITLE_AUTO_RETRY_MS = 1000;

export interface SubtitleWindow {
  start: number;
  end: number;
}

export function subtitleWindowAt(positionSeconds: number): SubtitleWindow {
  const safe = Number.isFinite(positionSeconds) && positionSeconds > 0 ? positionSeconds : 0;
  return subtitleWindowFor(Math.floor(safe / SUBTITLE_WINDOW_SECONDS) * SUBTITLE_WINDOW_SECONDS);
}

export function subtitleWindowFor(startSeconds: number): SubtitleWindow {
  const start = Math.max(0, Math.floor(startSeconds / SUBTITLE_WINDOW_SECONDS) * SUBTITLE_WINDOW_SECONDS);
  return { start, end: start + SUBTITLE_WINDOW_SECONDS };
}

export interface ParsedCue {
  start: number;
  end: number;
  text: string;
}

export interface VttParser {
  push(chunk: string): void;
  end(): void;
  readonly sawHeader: boolean;
}

function parseTimestamp(value: string): number | undefined {
  const pieces = value.trim().split(":");
  let hours = 0;
  let minutes: number;
  let seconds: number;
  if (pieces.length === 2) {
    minutes = Number(pieces[0]);
    seconds = Number(pieces[1]);
  } else if (pieces.length === 3) {
    hours = Number(pieces[0]);
    minutes = Number(pieces[1]);
    seconds = Number(pieces[2]);
  } else {
    return undefined;
  }
  if (!Number.isFinite(hours) || !Number.isFinite(minutes) || !Number.isFinite(seconds)) return undefined;
  if (hours < 0 || minutes < 0 || seconds < 0) return undefined;
  return hours * 3600 + minutes * 60 + seconds;
}

function parseTimingLine(line: string): { start: number; end: number } | undefined {
  const arrow = line.indexOf("-->");
  if (arrow < 0) return undefined;
  const left = line.slice(0, arrow).trim();
  const right = line.slice(arrow + 3).trim().split(/\s+/)[0] ?? "";
  const start = parseTimestamp(left);
  const end = parseTimestamp(right);
  if (start === undefined || end === undefined || end <= start) return undefined;
  return { start, end };
}

/** Incremental WebVTT parser: emits each cue as its terminating blank line arrives, so ffmpeg's live window
 *  output draws without waiting for the rest of the window. */
export function createVttParser(onCue: (cue: ParsedCue) => void): VttParser {
  let buffer = "";
  let sawHeader = false;
  let headerState: "start" | "header" | "body" = "start";
  let firstLine = true;
  let block: string[] = [];

  const flushBlock = () => {
    if (block.length === 0) return;
    const lines = block;
    block = [];
    const timingIndex = lines.findIndex((line) => line.includes("-->"));
    if (timingIndex < 0) return;
    const timing = parseTimingLine(lines[timingIndex] ?? "");
    if (timing === undefined) return;
    const text = lines
      .slice(timingIndex + 1)
      .join("\n")
      .trim();
    if (text === "") return;
    onCue({ start: timing.start, end: timing.end, text });
  };

  const processLine = (rawLine: string) => {
    let line = rawLine;
    if (line.endsWith("\r")) line = line.slice(0, -1);
    if (firstLine) {
      firstLine = false;
      if (line.charCodeAt(0) === 0xfeff) line = line.slice(1);
    }
    if (headerState === "start") {
      if (line.trim() === "") return;
      if (line.trimStart().startsWith("WEBVTT")) {
        sawHeader = true;
        headerState = "header";
        return;
      }
      headerState = "body";
    }
    if (headerState === "header") {
      if (line.trim() === "") {
        headerState = "body";
      }
      return;
    }
    if (line.trim() === "") {
      flushBlock();
      return;
    }
    block.push(line);
  };

  const push = (chunk: string) => {
    buffer += chunk;
    let newline = buffer.indexOf("\n");
    while (newline >= 0) {
      const line = buffer.slice(0, newline);
      buffer = buffer.slice(newline + 1);
      processLine(line);
      newline = buffer.indexOf("\n");
    }
  };

  const end = () => {
    if (buffer !== "") {
      processLine(buffer);
      buffer = "";
    }
    flushBlock();
  };

  return {
    push,
    end,
    get sawHeader() {
      return sawHeader;
    },
  };
}
