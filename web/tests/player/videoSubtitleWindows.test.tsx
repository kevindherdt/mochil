import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SUBTITLE_AUTO_RETRY_MS } from "../../src/features/library/subtitleWindows";

vi.mock("../../src/features/library/api/videoProgress", () => ({
  fetchVideoProgress: vi.fn(() => Promise.resolve({ position_seconds: 0, duration_seconds: 6000, revision: 0 })),
  saveVideoProgress: vi.fn(() => Promise.resolve()),
  saveVideoSeek: vi.fn(() => Promise.resolve()),
}));

class FakeVTTCue {
  startTime: number;
  endTime: number;
  text: string;
  constructor(startTime: number, endTime: number, text: string) {
    this.startTime = startTime;
    this.endTime = endTime;
    this.text = text;
  }
}

class FakeTextTrack {
  id: string;
  mode: "disabled" | "hidden" | "showing" = "disabled";
  cues: FakeVTTCue[] = [];
  private currentTime: () => number;
  private listeners = new Map<string, Set<() => void>>();
  constructor(id: string, currentTime: () => number) {
    this.id = id;
    this.currentTime = currentTime;
  }
  get activeCues() {
    const now = this.currentTime();
    return this.cues.filter((cue) => cue.startTime <= now && now < cue.endTime).map((cue) => ({ text: cue.text }));
  }
  addCue(cue: FakeVTTCue) {
    this.cues.push(cue);
    this.emit("cuechange");
  }
  removeCue(cue: FakeVTTCue) {
    const before = this.cues.length;
    this.cues = this.cues.filter((entry) => entry !== cue);
    if (this.cues.length !== before) this.emit("cuechange");
  }
  addEventListener(type: string, listener: () => void) {
    let set = this.listeners.get(type);
    if (set === undefined) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(listener);
  }
  removeEventListener(type: string, listener: () => void) {
    this.listeners.get(type)?.delete(listener);
  }
  emit(type: string) {
    for (const listener of this.listeners.get(type) ?? []) listener();
  }
}

const trackLists = new WeakMap<HTMLMediaElement, FakeTextTrack[]>();
const originalTextTracks = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, "textTracks");
const originalVTTCue = (globalThis as { VTTCue?: unknown }).VTTCue;

function tracksFor(video: HTMLMediaElement): FakeTextTrack[] {
  let list = trackLists.get(video);
  if (list === undefined) {
    list = [...video.querySelectorAll("track")].map(
      (element) => new FakeTextTrack(element.getAttribute("id") ?? "", () => Number(video.currentTime) || 0),
    );
    trackLists.set(video, list);
  }
  return list;
}

function trackById(video: HTMLMediaElement, id: string): FakeTextTrack {
  const track = tracksFor(video).find((entry) => entry.id === id);
  if (track === undefined) throw new Error(`missing fake text track ${id}`);
  return track;
}

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

const JELLYFIN_LIBRARY = "jellyfin-srv:conn-1:view-movies";
const subtitles = [
  { index: 3, language: "eng", text: true },
  { index: 4, title: "Signs", text: true },
];

interface FakeRequest {
  url: URL;
  signal: AbortSignal | undefined;
  resolveBody: (body: string) => void;
  fail: (status?: number) => void;
}

let requests: FakeRequest[] = [];
let preferenceRequests: { url: URL; method: string; body?: unknown }[] = [];

function request(index: number): FakeRequest {
  const entry = requests[index];
  if (entry === undefined) throw new Error(`missing fetch request ${index}`);
  return entry;
}

function installFetch() {
  requests = [];
  preferenceRequests = [];
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/video-preferences") {
      preferenceRequests.push({
        url,
        method: init?.method ?? "GET",
        body: init?.body === undefined ? undefined : JSON.parse(String(init.body)),
      });
      return Promise.resolve(new Response(null, { status: 204 }));
    }
    return new Promise<Response>((resolvePromise, rejectPromise) => {
      const signal = init?.signal ?? undefined;
      const onAbort = () => {
        rejectPromise(new DOMException("Aborted", "AbortError"));
      };
      signal?.addEventListener("abort", onAbort, { once: true });
      const request: FakeRequest = {
        url,
        signal,
        resolveBody: (body: string) => {
          signal?.removeEventListener("abort", onAbort);
          resolvePromise(new Response(body, { status: 200, headers: { "Content-Type": "text/vtt; charset=utf-8" } }));
        },
        fail: (status = 502) => {
          signal?.removeEventListener("abort", onAbort);
          resolvePromise(new Response("failed", { status }));
        },
      };
      requests.push(request);
    });
  });
  vi.stubGlobal("fetch", fetchMock);
}

async function settle(rounds = 30) {
  await act(async () => {
    for (let index = 0; index < rounds; index += 1) await Promise.resolve();
  });
}

function setVideoTime(video: HTMLVideoElement, seconds: number) {
  Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: seconds });
}

function dispatchTimeupdate(video: HTMLVideoElement, seconds: number) {
  setVideoTime(video, seconds);
  act(() => {
    video.dispatchEvent(new Event("timeupdate"));
  });
}

function renderPlayer(props: Partial<React.ComponentProps<typeof VideoPlayback>> = {}) {
  return render(
    <VideoPlayback
      libraryId={JELLYFIN_LIBRARY}
      itemId="movie-1"
      title="Episode"
      mediaRevision="r1"
      streamUrl="/videos/jellyfin-srv:conn-1:view-movies/movie-1/stream.mkv"
      hlsUrl={undefined}
      positionSeconds={125}
      durationSeconds={6000}
      audioTracks={[]}
      subtitleTracks={subtitles}
      onBack={() => {}}
      onOpenDetail={() => {}}
      {...props}
    />,
  );
}

function windowQuery(request: FakeRequest): { start: string | null; end: string | null; index: string } {
  const match = /\/api\/video-subtitles\/.+\/(\d+)\.vtt$/.exec(decodeURIComponent(request.url.pathname));
  return {
    start: request.url.searchParams.get("window_start"),
    end: request.url.searchParams.get("window_end"),
    index: match?.[1] ?? "",
  };
}

beforeEach(() => {
  installFetch();
  (globalThis as { VTTCue?: unknown }).VTTCue = FakeVTTCue;
  Object.defineProperty(HTMLMediaElement.prototype, "textTracks", {
    configurable: true,
    get(this: HTMLMediaElement) {
      return tracksFor(this);
    },
  });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  if (originalTextTracks === undefined) delete (HTMLMediaElement.prototype as { textTracks?: unknown }).textTracks;
  else Object.defineProperty(HTMLMediaElement.prototype, "textTracks", originalTextTracks);
  if (originalVTTCue === undefined) delete (globalThis as { VTTCue?: unknown }).VTTCue;
  else (globalThis as { VTTCue?: unknown }).VTTCue = originalVTTCue;
});

describe("VideoPlayback windowed remote subtitles", () => {
  it("loads only the window at the playhead and shows Loading subtitles until it arrives", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 125 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 125);
    expect(requests).toHaveLength(1);
    expect(windowQuery(request(0))).toEqual({ start: "120", end: "180", index: "3" });
    expect(request(0).url.searchParams.get("source")).toBeNull();
    expect(requests.every((request) => request.url.searchParams.has("window_start"))).toBe(true);
    expect(screen.getByText("Loading subtitles")).toBeTruthy();

    await act(async () => {
      request(0).resolveBody("WEBVTT\n\n00:02:01.000 --> 00:02:06.000\nAt the playhead\n");
    });
    await settle();
    expect(screen.queryByText("Loading subtitles")).toBeNull();
    await waitFor(() => expect(screen.getByText("At the playhead")).toBeTruthy());
    expect(trackById(video, "3").cues.map((cue) => cue.text)).toEqual(["At the playhead"]);
  });

  it("stays a little ahead of playback, one request at a time, and never chains windows ahead while paused", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 0 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 0);
    expect(requests).toHaveLength(1);
    expect(windowQuery(request(0))).toEqual({ start: "0", end: "60", index: "3" });
    await act(async () => {
      request(0).resolveBody("WEBVTT\n");
    });
    await settle();

    // Far from the border: no ahead request, paused.
    dispatchTimeupdate(video, 10);
    await settle();
    expect(requests).toHaveLength(1);

    // Within the small lead while paused: the next window is asked for once, not a chain.
    dispatchTimeupdate(video, 55);
    await settle();
    expect(requests).toHaveLength(2);
    expect(windowQuery(request(1))).toEqual({ start: "60", end: "120", index: "3" });
    await act(async () => {
      request(1).resolveBody("WEBVTT\n");
    });
    await settle();
    expect(requests).toHaveLength(2);

    // Approaching the next border asks for the following window; while it is in flight nothing else starts.
    act(() => {
      video.dispatchEvent(new Event("play"));
      video.dispatchEvent(new Event("playing"));
    });
    dispatchTimeupdate(video, 115);
    await settle();
    expect(requests).toHaveLength(3);
    expect(windowQuery(request(2))).toEqual({ start: "120", end: "180", index: "3" });
    dispatchTimeupdate(video, 118);
    await settle();
    expect(requests).toHaveLength(3);
    await act(async () => {
      request(2).resolveBody("WEBVTT\n");
    });
    await settle();
    expect(requests).toHaveLength(3);
  });

  it("does not request the next window before the lead while playing", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 0 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 0);
    expect(requests).toHaveLength(1);
    await act(async () => {
      request(0).resolveBody("WEBVTT\n");
    });
    await settle();
    act(() => {
      video.dispatchEvent(new Event("play"));
      video.dispatchEvent(new Event("playing"));
    });
    dispatchTimeupdate(video, 30);
    await settle();
    expect(requests).toHaveLength(1);
    dispatchTimeupdate(video, 46);
    await settle();
    expect(requests).toHaveLength(2);
    expect(windowQuery(request(1)).start).toBe("60");
  });

  it("on a seek loads the new place first and aborts the request that no longer matters", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 125 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 125);
    expect(requests).toHaveLength(1);
    const stale = request(0);

    dispatchTimeupdate(video, 305);
    await settle();
    expect(requests).toHaveLength(2);
    expect(stale.signal?.aborted).toBe(true);
    expect(windowQuery(request(1))).toEqual({ start: "300", end: "360", index: "3" });
    await act(async () => {
      request(1).resolveBody("WEBVTT\n\n00:05:05.000 --> 00:05:10.000\nSeeked line\n");
    });
    await settle();
    setVideoTime(video, 306);
    await waitFor(() => expect(screen.getByText("Seeked line")).toBeTruthy());
    await act(async () => {
      stale.resolveBody("WEBVTT\n\n00:02:05.000 --> 00:02:30.000\nStale line\n");
    });
    await settle();
    const cues = trackById(video, "3").cues.map((cue) => cue.text);
    expect(cues).toEqual(["Seeked line"]);
    expect(screen.queryByText("Stale line")).toBeNull();
  });

  it("adds border cues once across adjacent windows", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 0 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 0);
    expect(requests).toHaveLength(1);
    await act(async () => {
      request(0).resolveBody(
        "WEBVTT\n\n00:00:01.000 --> 00:00:05.000\nEarly line\n\n00:00:58.000 --> 00:01:02.000\nBorder line\n",
      );
    });
    await settle();
    const track = trackById(video, "3");
    expect(track.cues.map((cue) => cue.text)).toEqual(["Early line", "Border line"]);

    act(() => {
      video.dispatchEvent(new Event("play"));
      video.dispatchEvent(new Event("playing"));
    });
    dispatchTimeupdate(video, 58);
    await settle();
    expect(requests).toHaveLength(2);
    expect(windowQuery(request(1))).toEqual({ start: "60", end: "120", index: "3" });
    await act(async () => {
      request(1).resolveBody(
        "WEBVTT\n\n00:00:58.000 --> 00:01:02.000\nBorder line\n\n00:01:01.000 --> 00:01:03.000\nInside line\n",
      );
    });
    await settle();
    expect(track.cues.filter((cue) => cue.text === "Border line")).toHaveLength(1);
    expect(track.cues.filter((cue) => cue.text === "Inside line")).toHaveLength(1);

    dispatchTimeupdate(video, 62);
    setVideoTime(video, 62);
    await waitFor(() => expect(screen.getByText("Inside line")).toBeTruthy());
    expect(screen.queryByText("Border line")).toBeNull();
  });

  it("retries a failed playhead window once after a short wait, then shows the retry message and manual retry reloads the playhead window", async () => {
    vi.useFakeTimers();
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 125 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 125);
    expect(requests).toHaveLength(1);
    expect(windowQuery(request(0))).toEqual({ start: "120", end: "180", index: "3" });
    await act(async () => {
      request(0).fail(502);
    });
    await settle();
    expect(screen.getByText("Loading subtitles")).toBeTruthy();
    expect(screen.queryByText("Subtitles could not be loaded")).toBeNull();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(SUBTITLE_AUTO_RETRY_MS);
    });
    await settle();
    expect(requests).toHaveLength(2);
    expect(windowQuery(request(1))).toEqual({ start: "120", end: "180", index: "3" });
    await act(async () => {
      request(1).fail(502);
    });
    await settle();
    expect(screen.queryByText("Loading subtitles")).toBeNull();
    expect(screen.getByText("Subtitles could not be loaded")).toBeTruthy();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(SUBTITLE_AUTO_RETRY_MS * 4);
    });
    await settle();
    expect(requests).toHaveLength(2);

    fireEvent.click(screen.getByRole("button", { name: /retry/i }));
    await settle();
    expect(requests).toHaveLength(3);
    expect(windowQuery(request(2))).toEqual({ start: "120", end: "180", index: "3" });
    expect(screen.getByText("Loading subtitles")).toBeTruthy();
    await act(async () => {
      request(2).resolveBody("WEBVTT\n\n00:02:01.000 --> 00:02:06.000\nAfter manual retry\n");
    });
    await settle();
    expect(screen.queryByText("Subtitles could not be loaded")).toBeNull();
    expect(trackById(video, "3").cues.map((cue) => cue.text)).toEqual(["After manual retry"]);
  });

  it("a later window failing does not remove existing lines or show the error until the playhead reaches it", async () => {
    vi.useFakeTimers();
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 0 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 0);
    expect(requests).toHaveLength(1);
    await act(async () => {
      request(0).resolveBody("WEBVTT\n\n00:00:10.000 --> 00:00:12.000\nAlready here\n");
    });
    await settle();
    act(() => {
      video.dispatchEvent(new Event("play"));
      video.dispatchEvent(new Event("playing"));
    });
    dispatchTimeupdate(video, 50);
    await settle();
    expect(requests).toHaveLength(2);
    expect(windowQuery(request(1)).start).toBe("60");
    await act(async () => {
      request(1).fail(502);
    });
    await settle();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(SUBTITLE_AUTO_RETRY_MS);
    });
    await settle();
    expect(requests).toHaveLength(3);
    await act(async () => {
      request(2).fail(502);
    });
    await settle();
    expect(screen.queryByText("Subtitles could not be loaded")).toBeNull();
    expect(trackById(video, "3").cues.map((cue) => cue.text)).toEqual(["Already here"]);

    dispatchTimeupdate(video, 65);
    await settle();
    expect(screen.getByText("Subtitles could not be loaded")).toBeTruthy();
    expect(trackById(video, "3").cues.map((cue) => cue.text)).toEqual(["Already here"]);
  });

  it("shows exactly the chosen track in simulated native fullscreen and adds lines that arrive during fullscreen", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 125 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 125);
    const track3 = trackById(video, "3");
    const track4 = trackById(video, "4");
    expect(requests).toHaveLength(1);
    expect(screen.getByText("Loading subtitles")).toBeTruthy();

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(track3.mode).toBe("showing");
    expect(track4.mode).toBe("disabled");

    await act(async () => {
      request(0).resolveBody("WEBVTT\n\n00:02:01.000 --> 00:02:06.000\nFullscreen line\n");
    });
    await settle();
    expect(track3.mode).toBe("showing");
    expect(track4.mode).toBe("disabled");
    expect(track3.cues.map((cue) => cue.text)).toEqual(["Fullscreen line"]);
    // The page overlay is hidden in native fullscreen; the chosen track carries the lines.
    expect(screen.queryByText("Fullscreen line")).toBeNull();
  });

  it("track switches and Off keep working for windowed subtitles", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 125 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 125);
    const track3 = trackById(video, "3");
    const track4 = trackById(video, "4");
    expect(requests).toHaveLength(1);

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Signs" }));
    await settle();
    expect(requests).toHaveLength(2);
    expect(windowQuery(request(1))).toEqual({ start: "120", end: "180", index: "4" });
    expect(track3.mode).toBe("disabled");
    expect(track4.mode).toBe("hidden");
    await act(async () => {
      request(1).resolveBody("WEBVTT\n\n00:02:01.000 --> 00:02:06.000\nSigns line\n");
    });
    await settle();
    expect(track4.cues.map((cue) => cue.text)).toEqual(["Signs line"]);
    expect(track3.cues).toEqual([]);

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    await settle();
    expect(track4.mode).toBe("disabled");
    expect(screen.queryByText("Loading subtitles")).toBeNull();
  });

  it("remembers a subtitle picked in the native fullscreen menu", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3, positionSeconds: 125 });
    const video = container.querySelector("video")!;
    setVideoTime(video, 125);
    const track3 = trackById(video, "3");
    const track4 = trackById(video, "4");
    expect(requests).toHaveLength(1);

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    act(() => {
      track3.mode = "disabled";
      track4.mode = "showing";
      video.dispatchEvent(new Event("webkitendfullscreen"));
    });
    await settle();
    const saved = preferenceRequests.find((entry) => entry.method === "PUT");
    expect(saved?.body).toEqual({ subtitle_language: "Signs" });
    expect(saved?.url.searchParams.get("library")).toBe(JELLYFIN_LIBRARY);
  });
});
