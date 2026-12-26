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
const BLOCKED_HINT = "This browser blocked playback. Tap play again.";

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

function stubPlay(video: HTMLVideoElement, order?: string[]) {
  const play = vi.fn(() => {
    order?.push("play");
    return Promise.resolve();
  });
  video.play = play as unknown as HTMLVideoElement["play"];
  return play;
}

function stubPaused(video: HTMLVideoElement, isPaused: () => boolean) {
  Object.defineProperty(video, "paused", { configurable: true, get: isPaused });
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

describe("VideoPlayback auto-start on ordinary open", () => {
  it("starts a direct stream once after applying the saved resume position", async () => {
    const { container } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const order: string[] = [];
    const play = stubPlay(video, order);
    const setTime = Object.getOwnPropertyDescriptor(video, "currentTime")!.set!;
    Object.defineProperty(video, "currentTime", {
      configurable: true,
      get: () => time.get(),
      set: (value: number) => {
        order.push(`seek:${value}`);
        setTime.call(video, value);
      },
    });

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.get()).toBe(1200);
    expect(order).toEqual(["seek:1200", "play"]);
  });

  it("starts a direct stream from the beginning when there is no saved position", async () => {
    const { container } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 0,
    });
    const video = container.querySelector("video")!;
    trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
  });

  it("starts an HLS stream once after applying the saved resume position", async () => {
    const { video, instance } = await mountHls({ positionSeconds: 1200 });
    const time = trackedTime(video);
    const order: string[] = [];
    const play = stubPlay(video, order);
    const setTime = Object.getOwnPropertyDescriptor(video, "currentTime")!.set!;
    Object.defineProperty(video, "currentTime", {
      configurable: true,
      get: () => time.get(),
      set: (value: number) => {
        order.push(`seek:${value}`);
        setTime.call(video, value);
      },
    });

    act(() => {
      instance.emit("manifestParsed");
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.get()).toBe(1200);
    expect(order).toEqual(["seek:1200", "play"]);
  });

  it("starts a native HLS stream once after applying the saved resume position", async () => {
    const { video } = await mountNative({ positionSeconds: 1200 });
    const time = trackedTime(video);
    const order: string[] = [];
    const play = stubPlay(video, order);
    const setTime = Object.getOwnPropertyDescriptor(video, "currentTime")!.set!;
    Object.defineProperty(video, "currentTime", {
      configurable: true,
      get: () => time.get(),
      set: (value: number) => {
        order.push(`seek:${value}`);
        setTime.call(video, value);
      },
    });

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.get()).toBe(1200);
    expect(order).toEqual(["seek:1200", "play"]);
  });
});

describe("VideoPlayback auto-start respects pausing before the stream is ready", () => {
  it("does not start a direct stream paused before metadata", async () => {
    const { container } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).not.toHaveBeenCalled();
    expect(time.get()).toBe(1200);
  });

  it("does not start an HLS stream paused before the manifest is parsed", async () => {
    const { video, instance } = await mountHls({ positionSeconds: 1200 });
    const time = trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    act(() => {
      instance.emit("manifestParsed");
    });
    await act(async () => {});

    expect(play).not.toHaveBeenCalled();
    expect(time.get()).toBe(1200);
  });

  it("does not start a native HLS stream paused before metadata", async () => {
    const { video } = await mountNative({ positionSeconds: 1200 });
    const time = trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).not.toHaveBeenCalled();
    expect(time.get()).toBe(1200);
  });

  it("does not start a direct stream left before metadata arrives", async () => {
    const { container, unmount } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = container.querySelector("video")!;
    const play = stubPlay(video);

    unmount();
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).not.toHaveBeenCalled();
  });

  it("does not start an HLS stream left before the manifest is parsed", async () => {
    const { video, instance, unmount } = await mountHls({ positionSeconds: 1200 });
    const play = stubPlay(video);

    unmount();
    act(() => {
      instance.emit("manifestParsed");
    });
    await act(async () => {});

    expect(play).not.toHaveBeenCalled();
  });
});

describe("VideoPlayback starts exactly once per open", () => {
  it("does not restart a paused direct stream on a re-render, progress save or late metadata", async () => {
    const view = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = view.container.querySelector("video")!;
    const time = trackedTime(video);
    Object.defineProperty(video, "duration", { configurable: true, value: 6000 });
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);

    act(() => {
      video.dispatchEvent(new Event("playing"));
    });
    act(() => {
      video.dispatchEvent(new Event("pause"));
    });

    view.rerender(
      playerElement({ streamUrl: DIRECT_URL, hlsUrl: undefined, positionSeconds: 1300 }),
    );
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });

    const original = Object.getOwnPropertyDescriptor(document, "visibilityState");
    try {
      Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
      act(() => {
        document.dispatchEvent(new Event("visibilitychange"));
      });
      await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalled());
      Object.defineProperty(document, "visibilityState", { configurable: true, value: "visible" });
      act(() => {
        document.dispatchEvent(new Event("visibilitychange"));
      });
    } finally {
      if (original === undefined) delete (document as { visibilityState?: unknown }).visibilityState;
      else Object.defineProperty(document, "visibilityState", original);
    }
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.writes).toEqual([1200]);
  });

  it("does not restart a paused HLS stream on a later manifest event or re-render", async () => {
    const view = await mountHls({ positionSeconds: 1200 });
    const { video, instance } = view;
    const time = trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      instance.emit("manifestParsed");
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);

    act(() => {
      video.dispatchEvent(new Event("playing"));
    });
    act(() => {
      video.dispatchEvent(new Event("pause"));
    });

    view.rerender(playerElement({ positionSeconds: 1300 }));
    act(() => {
      instance.emit("manifestParsed");
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.writes).toEqual([1200]);
  });

  it("does not restart a paused native HLS stream on a late metadata event", async () => {
    const { video } = await mountNative({ positionSeconds: 1200 });
    const time = trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);

    act(() => {
      video.dispatchEvent(new Event("playing"));
    });
    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.writes).toEqual([1200]);
  });
});

describe("VideoPlayback keeps play state across source switches", () => {
  async function mountSwitchableHls() {
    const view = await mountHls({
      positionSeconds: 1200,
      audioTracks: [
        { index: 1, default: true },
        { index: 2 },
      ],
    });
    const video = view.video;
    const time = trackedTime(video);
    let paused = true;
    stubPaused(video, () => paused);
    const play = stubPlay(video);
    act(() => {
      view.instance.emit("manifestParsed");
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    return {
      ...view,
      time,
      play,
      setPaused: (value: boolean) => {
        paused = value;
      },
    };
  }

  it("keeps playing through an audio track switch", async () => {
    const view = await mountSwitchableHls();
    const { time, play } = view;
    view.setPaused(false);
    time.set(420);
    time.writes.length = 0;

    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Track 2" }));
    await waitFor(() => expect(hls.sources.length).toBe(2));
    act(() => {
      hls.instances.at(-1)!.emit("manifestParsed");
    });
    await act(async () => {});

    expect(time.writes).toEqual([420]);
    expect(play).toHaveBeenCalledTimes(2);
  });

  it("keeps a paused video paused through an audio track switch", async () => {
    const view = await mountSwitchableHls();
    const { time, play } = view;
    view.setPaused(true);
    time.set(420);
    time.writes.length = 0;

    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Track 2" }));
    await waitFor(() => expect(hls.sources.length).toBe(2));
    act(() => {
      hls.instances.at(-1)!.emit("manifestParsed");
    });
    await act(async () => {});

    expect(time.writes).toEqual([420]);
    expect(play).toHaveBeenCalledTimes(1);
  });

  async function mountVersionSwitchable(streamUrl: string | undefined) {
    const isDirect = streamUrl !== undefined;
    const view = renderPlayer({
      streamUrl,
      hlsUrl: isDirect ? undefined : "/api/video-hls/films/a-film/1/index.m3u8",
      sourceId: "src-a",
      positionSeconds: 1200,
      audioTracks: [{ index: 1, default: true }],
      versions: [
        { id: "src-a", label: "Version A" },
        { id: "src-b", label: "Version B" },
      ],
    });
    if (isDirect) {
      await waitFor(() => expect(view.container.querySelector("video")).not.toBeNull());
    } else {
      await waitFor(() => expect(hls.sources.length).toBe(1));
    }
    const video = view.container.querySelector("video")!;
    const time = trackedTime(video);
    let paused = true;
    stubPaused(video, () => paused);
    const play = stubPlay(video);
    if (isDirect) {
      act(() => {
        video.dispatchEvent(new Event("loadedmetadata"));
      });
    } else {
      act(() => {
        hls.instances.at(-1)!.emit("manifestParsed");
      });
    }
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    return {
      ...view,
      video,
      time,
      play,
      setPaused: (value: boolean) => {
        paused = value;
      },
    };
  }

  for (const [label, streamUrl] of [
    ["HLS version", undefined],
    ["direct version", DIRECT_URL],
  ] as const) {
    it(`keeps playing through a ${label} switch`, async () => {
      const view = await mountVersionSwitchable(streamUrl);
      view.setPaused(false);
      view.time.set(420);
      view.time.writes.length = 0;

      fireEvent.click(screen.getByRole("button", { name: "Version" }));
      fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
      await waitFor(() => expect(view.time.get()).toBe(420));
      if (streamUrl === undefined) {
        await waitFor(() => expect(hls.sources.length).toBe(2));
        act(() => {
          hls.instances.at(-1)!.emit("manifestParsed");
        });
      } else {
        await waitFor(() => expect(view.video.getAttribute("src")).toContain("source=src-b"));
        act(() => {
          view.video.dispatchEvent(new Event("loadedmetadata"));
        });
      }
      await act(async () => {});

      expect(view.time.writes).toEqual([420]);
      expect(view.play).toHaveBeenCalledTimes(2);
    });

    it(`keeps a paused video paused through a ${label} switch`, async () => {
      const view = await mountVersionSwitchable(streamUrl);
      view.setPaused(true);
      view.time.set(420);
      view.time.writes.length = 0;

      fireEvent.click(screen.getByRole("button", { name: "Version" }));
      fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
      await waitFor(() => expect(view.time.get()).toBe(420));
      if (streamUrl === undefined) {
        await waitFor(() => expect(hls.sources.length).toBe(2));
        act(() => {
          hls.instances.at(-1)!.emit("manifestParsed");
        });
      } else {
        await waitFor(() => expect(view.video.getAttribute("src")).toContain("source=src-b"));
        act(() => {
          view.video.dispatchEvent(new Event("loadedmetadata"));
        });
      }
      await act(async () => {});

      expect(view.time.writes).toEqual([420]);
      expect(view.play).toHaveBeenCalledTimes(1);
    });
  }
});

describe("VideoPlayback refused autoplay", () => {
  it("shows the tap-again hint without the error screen and plays on the first tap", async () => {
    const { container } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    stubPaused(video, () => true);
    const play = vi.fn();
    video.play = play as unknown as HTMLVideoElement["play"];
    play
      .mockRejectedValueOnce(new DOMException("autoplay blocked", "NotAllowedError"))
      .mockResolvedValue(undefined);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(play).toHaveBeenCalledTimes(1);
    expect(time.get()).toBe(1200);
    expect(video.muted).toBe(false);
    expect(screen.getByText(BLOCKED_HINT)).toBeTruthy();
    expect(container.querySelector("video")).toBe(video);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(screen.queryByText("Back to the film")).toBeNull();
    const playButtons = screen.getAllByRole("button", { name: "Play" });
    expect(playButtons.length).toBeGreaterThan(0);

    fireEvent.click(playButtons[0]!);
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(2);
    expect(video.muted).toBe(false);

    act(() => {
      video.dispatchEvent(new Event("playing"));
    });
    expect(screen.queryByText(BLOCKED_HINT)).toBeNull();
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(screen.getByRole("button", { name: "Pause" })).toBeTruthy();
  });
});

describe("VideoPlayback resume progress safety", () => {
  it("does not save progress at zero for a resumed video", async () => {
    const { container } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    Object.defineProperty(video, "duration", { configurable: true, value: 6000 });
    stubPaused(video, () => false);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    expect(time.get()).toBe(1200);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalled());
    for (const [payload] of progressApi.saveVideoProgress.mock.calls) {
      expect((payload as { positionSeconds: number }).positionSeconds).not.toBe(0);
    }
    expect(progressApi.saveVideoProgress).toHaveBeenLastCalledWith(
      expect.objectContaining({ positionSeconds: 1200 }),
    );
  });
});

describe("VideoPlayback retry after a playback error", () => {
  it("continues playing from the kept position after retrying an HLS stream", async () => {
    const { container } = renderPlayer({ positionSeconds: 1200 });
    await waitFor(() => expect(hls.sources.length).toBe(1));
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);
    const first = hls.instances.at(-1)!;

    act(() => {
      first.emit("manifestParsed");
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
    expect(time.get()).toBe(1200);

    time.set(1500);
    act(() => {
      first.emit("error", { fatal: true, type: "otherError" });
    });
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(hls.sources.length).toBe(2));
    const retried = container.querySelector("video")!;
    expect(retried).toBe(video);
    const retriedTime = trackedTime(retried);
    const order: string[] = [];
    const retriedPlay = stubPlay(retried, order);
    const setTime = Object.getOwnPropertyDescriptor(retried, "currentTime")!.set!;
    Object.defineProperty(retried, "currentTime", {
      configurable: true,
      get: () => retriedTime.get(),
      set: (value: number) => {
        order.push(`seek:${value}`);
        setTime.call(retried, value);
      },
    });
    act(() => {
      hls.instances.at(-1)!.emit("manifestParsed");
    });
    await act(async () => {});

    expect(retriedPlay).toHaveBeenCalledTimes(1);
    expect(retriedTime.get()).toBe(1500);
    expect(order).toEqual(["seek:1500", "play"]);
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
  });

  it("continues playing from the kept position after retrying a direct stream", async () => {
    const { container } = renderPlayer({
      streamUrl: DIRECT_URL,
      hlsUrl: undefined,
      positionSeconds: 1200,
    });
    const video = container.querySelector("video")!;
    const time = trackedTime(video);
    const play = stubPlay(video);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);

    time.set(900);
    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(container.querySelector("video")).toBe(video));
    const retried = container.querySelector("video")!;
    const retriedTime = trackedTime(retried);
    const order: string[] = [];
    const retriedPlay = stubPlay(retried, order);
    const setTime = Object.getOwnPropertyDescriptor(retried, "currentTime")!.set!;
    Object.defineProperty(retried, "currentTime", {
      configurable: true,
      get: () => retriedTime.get(),
      set: (value: number) => {
        order.push(`seek:${value}`);
        setTime.call(retried, value);
      },
    });
    act(() => {
      retried.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});

    expect(retriedPlay).toHaveBeenCalledTimes(1);
    expect(retriedTime.get()).toBe(900);
    expect(order).toEqual(["seek:900", "play"]);
  });
});
