import { describe, expect, it } from "vitest";
import {
  SUBTITLE_WINDOW_SECONDS,
  createVttParser,
  subtitleWindowAt,
  subtitleWindowFor,
  type ParsedCue,
} from "../../src/features/library/subtitleWindows";

describe("subtitle window alignment", () => {
  it("snaps a playhead into fixed 60 second windows", () => {
    expect(SUBTITLE_WINDOW_SECONDS).toBe(60);
    expect(subtitleWindowAt(0)).toEqual({ start: 0, end: 60 });
    expect(subtitleWindowAt(59.9)).toEqual({ start: 0, end: 60 });
    expect(subtitleWindowAt(60)).toEqual({ start: 60, end: 120 });
    expect(subtitleWindowAt(305)).toEqual({ start: 300, end: 360 });
    expect(subtitleWindowFor(120)).toEqual({ start: 120, end: 180 });
  });

  it("treats negative positions as the start", () => {
    expect(subtitleWindowAt(-10)).toEqual({ start: 0, end: 60 });
  });
});

describe("streaming WebVTT parser", () => {
  it("emits complete cues as chunks arrive, including across chunk boundaries", () => {
    const cues: ParsedCue[] = [];
    const parser = createVttParser((cue) => cues.push(cue));
    parser.push("WEB");
    parser.push("VTT\n\n00:00:01.000 --> 00:00:02.500\nFirst ");
    expect(cues).toHaveLength(0);
    parser.push("line\nsecond line\n\n00:");
    expect(cues).toEqual([{ start: 1, end: 2.5, text: "First line\nsecond line" }]);
    parser.push("00:03.250 --> 00:00:04.000 align:start\nThird\n");
    expect(cues).toHaveLength(1);
    parser.end();
    expect(cues).toEqual([
      { start: 1, end: 2.5, text: "First line\nsecond line" },
      { start: 3.25, end: 4, text: "Third" },
    ]);
    expect(parser.sawHeader).toBe(true);
  });

  it("handles CRLF, the WEBVTT header block, cue identifiers and an empty window", () => {
    const cues: ParsedCue[] = [];
    const parser = createVttParser((cue) => cues.push(cue));
    parser.push("\ufeffWEBVTT\r\nX-TIMESTAMP-MAP=LOCAL:00:00:00.000\r\n\r\ncue-id\r\n01:00:00.000 --> 01:00:01.000\r\nAt one hour\r\n\r\n");
    parser.end();
    expect(cues).toEqual([{ start: 3600, end: 3601, text: "At one hour" }]);
    expect(parser.sawHeader).toBe(true);

    const emptyCues: ParsedCue[] = [];
    const empty = createVttParser((cue) => emptyCues.push(cue));
    empty.push("WEBVTT\n");
    empty.end();
    expect(emptyCues).toEqual([]);
    expect(empty.sawHeader).toBe(true);
  });

  it("does not report a header for arbitrary non-WebVTT text", () => {
    const parser = createVttParser(() => {});
    parser.push("<html>not a subtitle</html>\n");
    parser.end();
    expect(parser.sawHeader).toBe(false);
  });
});
