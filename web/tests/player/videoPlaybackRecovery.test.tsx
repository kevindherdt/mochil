import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const hls = vi.hoisted(() => {
  const sources: string[] = [];
  const instances: FakeHls[] = [];
  const state = { native: false, failLoad: false };
  class FakeHls {
    static isSupported() {
      return true;
    }
    static Events = {
      MEDIA_ATTACHED: "mediaAttached",
      MANIFEST_PARSED: "manifestParsed",
      FRAG_LOADED: "fragLoaded",
      ERROR: "error",
    };
    private attached = false;
    private handlers: Record<string, ((event: string, data: unknown) => void)[]> = {};
    attachMedia = vi.fn(() => {
      this.attached = true;
    });
    loadSource = vi.fn((url: string) => {
      sources.push(url);
    });
    destroy = vi.fn();
    emit = (event: string, data: unknown = {}) => {
      for (const listener of this.handlers[event] ?? []) listener(event, data);
    };
    on(event: string, listener: (event: string, data: unknown) => void) {
      (this.handlers[event] ??= []).push(listener);
      if (event === "mediaAttached" && this.attached) listener(event, {});
    }
    constructor() {
      instances.push(this);
    }
  }
  return { sources, instances, state, FakeHls };
});

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => (hls.state.failLoad ? Promise.reject(new Error("unavailable")) : Promise.resolve(hls.FakeHls)),
  nativeHlsSupport: () => hls.state.native,
}));

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

const HLS_URL = "/api/video-hls/films/a-film/index.m3u8";
const DIRECT_URL = "/api/video-stream/films/a-film";

type PlayerProps = Partial<React.ComponentProps<typeof VideoPlayback>>;

function playerElement(props: PlayerProps = {}) {
  return (
    <VideoPlayback
      libraryId="films"
      itemId="a-film"
      title="A film"
      mediaRevision="r1"
      streamUrl={undefined}
      hlsUrl={HLS_URL}
      positionSeconds={0}
      durationSeconds={6000}
      audioTracks={[]}
      subtitleTracks={[]}
      onBack={() => {}}
      onOpenDetail={() => {}}
      {...props}
    />
  );
}

function renderPlayer(props: PlayerProps = {}) {
  return render(playerElement(props));
}

function trackedTime(video: HTMLVideoElement, initial = 0) {
  let time = initial;
  const writes: number[] = [];
  Object.defineProperty(video, "currentTime", {
    configurable: true,
    get: () => time,
    set: (value: number) => {
      time = value;
      writes.push(value);
    },
  });
  return {
    writes,
    get: () => time,
    set: (value: number) => {
      time = value;
    },
  };
}

function trackedSrc(video: HTMLVideoElement) {
  let value = video.getAttribute("src") ?? "";
  const writes: string[] = [];
  Object.defineProperty(video, "src", {
    configurable: true,
    get: () => value,
    set: (next: string) => {
      value = next;
      writes.push(next);
      video.setAttribute("src", next);
    },
  });
  return writes;
}

function stubPlay(video: HTMLVideoElement) {
  const play = vi.fn(() => Promise.resolve());
  video.play = play as unknown as HTMLVideoElement["play"];
  return play;
}

async function mountHls(props: PlayerProps = {}) {
  const view = renderPlayer(props);
  await waitFor(() => expect(hls.sources.length).toBe(1));
  const video = view.container.querySelector("video")!;
  const instance = hls.instances.at(-1)!;
  return { ...view, video, instance };
}

async function mountNative(props: PlayerProps = {}) {
  hls.state.native = true;
  hls.state.failLoad = true;
  const view = renderPlayer(props);
  await waitFor(() => expect(view.container.querySelector("video")?.getAttribute("src")).toBe(HLS_URL));
  const video = view.container.querySelector("video")!;
  return { ...view, video };
}

beforeEach(() => {
  hls.sources.length = 0;
  hls.instances.length = 0;
  hls.state.native = false;
  hls.state.failLoad = false;
  progressApi.fetchVideoProgress.mockReset();
  progressApi.saveVideoProgress.mockReset();
  progressApi.saveVideoSeek.mockReset();
  progressApi.fetchVideoProgress.mockResolvedValue({
    position_seconds: 0,
    duration_seconds: 6000,
    revision: 0,
  });
  progressApi.saveVideoProgress.mockResolvedValue(undefined);
  progressApi.saveVideoSeek.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.clearAllTimers();
});

describe("VideoPlayback keeps the video element through errors", () => {
  it("draws the error, Retry and Back over the same mounted video element", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    trackedTime(video);
    stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});

    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Back to the film" })).toBeTruthy();
    expect(container.querySelector("video")).toBe(video);

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await act(async () => {});
    expect(container.querySelector("video")).toBe(video);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
  });
});

describe("VideoPlayback automatic media error recovery", () => {
  it("reloads a direct stream once at the kept position and resumes playing, then stops without progress", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);
    video.setAttribute("src", DIRECT_URL);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    const srcWrites = trackedSrc(video);
    play.mockClear();

    time.set(900);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("timeupdate"));
    });

    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});

    expect(srcWrites).toEqual([DIRECT_URL]);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(container.querySelector("video")).toBe(video);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(time.get()).toBe(900);
    expect(play).toHaveBeenCalledTimes(1);

    // The recovered stream reported playback but never advanced: a second error must not reload again.
    act(() => {
      video.dispatchEvent(new Event("playing"));
    });
    play.mockClear();
    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(srcWrites).toEqual([DIRECT_URL]);
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
  });

  it("allows another automatic reload only after playback advances past the recovered point", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    stubPlay(video);
    video.setAttribute("src", DIRECT_URL);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    const srcWrites = trackedSrc(video);

    time.set(500);
    act(() => {
      video.dispatchEvent(new Event("playing"));
    });
    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(srcWrites).toEqual([DIRECT_URL]);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
      video.dispatchEvent(new Event("playing"));
    });
    // Advance past the kept position.
    time.set(502);
    act(() => {
      video.dispatchEvent(new Event("timeupdate"));
    });
    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});

    expect(srcWrites).toEqual([DIRECT_URL, DIRECT_URL]);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
  });

  it("keeps a paused direct stream paused on recovery at the kept position", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);
    video.setAttribute("src", DIRECT_URL);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    play.mockClear();
    const srcWrites = trackedSrc(video);

    time.set(700);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("pause"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});

    expect(srcWrites).toEqual([DIRECT_URL]);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(time.get()).toBe(700);
    expect(play).not.toHaveBeenCalled();
  });

  it("reloads the HLS library source with a fresh playlist once at the kept position", async () => {
    const view = await mountHls();
    const { video } = view;
    const time = trackedTime(video);
    const play = stubPlay(video);
    const first = view.instance;
    act(() => {
      first.emit("manifestParsed");
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    play.mockClear();

    time.set(1500);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("timeupdate"));
    });
    act(() => {
      first.emit("error", { fatal: true, type: "networkError" });
    });
    await waitFor(() => expect(hls.sources.length).toBe(2));
    expect(first.destroy).toHaveBeenCalled();
    expect(hls.sources).toEqual([HLS_URL, HLS_URL]);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(view.container.querySelector("video")).toBe(video);

    const second = hls.instances.at(-1)!;
    act(() => {
      second.emit("manifestParsed");
    });
    await act(async () => {});
    expect(time.get()).toBe(1500);
    expect(play).toHaveBeenCalledTimes(1);

    // Reported playing after recovery but did not advance: fail instead of starting another request loop.
    act(() => {
      video.dispatchEvent(new Event("playing"));
      second.emit("error", { fatal: true, type: "networkError" });
    });
    await act(async () => {});
    expect(hls.sources.length).toBe(2);
    expect(hls.instances.length).toBe(2);
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
  });

  it("keeps a paused HLS library stream paused on recovery", async () => {
    const view = await mountHls();
    const { video } = view;
    const time = trackedTime(video);
    const play = stubPlay(video);
    act(() => {
      view.instance.emit("manifestParsed");
    });
    await act(async () => {});
    play.mockClear();

    time.set(420);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("pause"));
      view.instance.emit("error", { fatal: true, type: "otherError" });
    });
    await waitFor(() => expect(hls.sources.length).toBe(2));
    act(() => {
      hls.instances.at(-1)!.emit("manifestParsed");
    });
    await act(async () => {});
    expect(time.get()).toBe(420);
    expect(play).not.toHaveBeenCalled();
  });

  it("reloads native HLS at the kept position once, playing or paused as before", async () => {
    const { video } = await mountNative();
    const time = trackedTime(video);
    const play = stubPlay(video);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    play.mockClear();
    const srcWrites = trackedSrc(video);

    time.set(800);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});

    expect(srcWrites).toEqual([HLS_URL]);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(time.get()).toBe(800);
    expect(play).toHaveBeenCalledTimes(1);

    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(srcWrites).toEqual([HLS_URL]);
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
  });

  it("stays paused on native HLS recovery when the video was paused", async () => {
    const { video } = await mountNative();
    const time = trackedTime(video);
    const play = stubPlay(video);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    play.mockClear();
    const srcWrites = trackedSrc(video);

    time.set(640);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("pause"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(srcWrites).toEqual([HLS_URL]);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(time.get()).toBe(640);
    expect(play).not.toHaveBeenCalled();
  });
});

describe("VideoPlayback final failure in native fullscreen", () => {
  it("leaves native fullscreen so the error and Retry are visible, and Retry resumes at the kept position", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);
    const enter = vi.fn();
    const exit = vi.fn();
    Object.defineProperty(video, "webkitEnterFullscreen", { configurable: true, value: enter });
    Object.defineProperty(video, "webkitExitFullscreen", { configurable: true, value: exit });
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    const fullscreen = screen.getByRole("button", { name: "Fullscreen" });
    fireEvent.click(fullscreen);
    expect(enter).toHaveBeenCalledTimes(1);
    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(fullscreen.getAttribute("aria-pressed")).toBe("true");

    const srcWrites = trackedSrc(video);
    time.set(640);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(srcWrites).toEqual([DIRECT_URL]);
    expect(exit).not.toHaveBeenCalled();

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});

    expect(exit).toHaveBeenCalledTimes(1);
    expect(fullscreen.getAttribute("aria-pressed")).toBe("false");
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
    expect(container.querySelector("video")).toBe(video);

    play.mockClear();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await act(async () => {});
    expect(srcWrites).toEqual([DIRECT_URL, DIRECT_URL]);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(time.get()).toBe(640);
    expect(play).toHaveBeenCalledTimes(1);
  });
});

describe("VideoPlayback pressing play on a failed element", () => {
  it("starts recovery at the kept position inside the press when the element has an error", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);
    video.setAttribute("src", DIRECT_URL);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    play.mockClear();
    const srcWrites = trackedSrc(video);

    time.set(450);
    Object.defineProperty(video, "error", { configurable: true, value: { code: 4 } });
    fireEvent.click(screen.getAllByRole("button", { name: "Play" })[0]!);

    expect(srcWrites).toEqual([DIRECT_URL]);
    expect(play).toHaveBeenCalledTimes(1);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(time.get()).toBe(450);
  });

  it("starts recovery inside the press when the element has no usable source", async () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    trackedTime(video);
    const play = stubPlay(video);
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    play.mockClear();

    video.removeAttribute("src");
    fireEvent.click(screen.getAllByRole("button", { name: "Play" })[0]!);

    expect(video.getAttribute("src")).toBe(DIRECT_URL);
    expect(play).toHaveBeenCalledTimes(1);
  });

  it("recovers an HLS library stream when play is pressed on its failed element", async () => {
    const view = await mountHls();
    act(() => {
      view.instance.emit("error", { fatal: true, type: "otherError" });
    });
    await act(async () => {});
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
    expect(hls.sources.length).toBe(1);

    fireEvent.keyDown(window, { key: " " });
    await waitFor(() => expect(hls.sources.length).toBe(2));
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(view.container.querySelector("video")).toBe(view.video);
  });
});
