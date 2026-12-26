import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const hls = vi.hoisted(() => {
  const sources: string[] = [];
  const instances: { emit: (event: string, data?: unknown) => void }[] = [];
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
const PLAY_BLOCKED_HINT = "This browser blocked playback. Tap play again.";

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

function setMedia(video: HTMLVideoElement, position: number, duration: number) {
  Object.defineProperty(video, "duration", { configurable: true, value: duration });
  Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: position });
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

describe("VideoPlayback media error recovery", () => {
  it("leaves Opening… on a direct-stream error and retries by reloading the stream", () => {
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    expect(screen.getByText("Opening…")).toBeTruthy();

    act(() => {
      video.dispatchEvent(new Event("error"));
    });

    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Back to the film" })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    const retried = container.querySelector("video")!;
    expect(retried).toBe(video);
    expect(retried.getAttribute("src")).toBe(DIRECT_URL);
    expect(screen.getByText("Opening…")).toBeTruthy();
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
  });

  it("leaves Opening… on a native-HLS error and retries by reloading the stream", async () => {
    hls.state.native = true;
    hls.state.failLoad = true;
    const { container } = renderPlayer();
    await act(async () => {});
    const video = container.querySelector("video")!;
    expect(video.getAttribute("src")).toBe(HLS_URL);

    act(() => {
      video.dispatchEvent(new Event("error"));
    });

    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await act(async () => {});
    const retried = container.querySelector("video")!;
    expect(retried).toBe(video);
    expect(retried.getAttribute("src")).toBe(HLS_URL);
  });

  it("ignores a media error from a source that has been removed", () => {
    const { container, rerender } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;

    rerender(playerElement({ streamUrl: undefined, hlsUrl: undefined }));
    act(() => {
      video.dispatchEvent(new Event("error"));
    });

    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(container.querySelector("video")).toBe(video);
  });

  it("ignores a late fatal error from the hls.js instance that was replaced", async () => {
    renderPlayer({ audioTracks: [{ index: 1, default: true }, { index: 2 }] });
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8"));
    const oldInstance = hls.instances.at(-1)!;

    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Track 2" }));
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/films/a-film/2/index.m3u8"));

    act(() => {
      oldInstance.emit("error", { fatal: true, type: "otherError" });
    });

    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
  });

  it("closes only the open track menu on Escape and returns focus to its trigger", async () => {
    const onBack = vi.fn();
    renderPlayer({
      audioTracks: [{ index: 1, default: true }, { index: 2 }],
      subtitleTracks: [{ index: 3, language: "spa", text: true }],
      onBack,
    });
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8"));
    const trigger = screen.getByRole("button", { name: "Subtitles" });
    trigger.focus();
    fireEvent.click(trigger);
    const item = screen.getByRole("menuitemradio", { name: "SPA" });
    item.focus();

    fireEvent.keyDown(item, { key: "Escape" });

    expect(screen.queryByRole("menu")).toBeNull();
    expect(onBack).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(trigger);
  });
});

describe("VideoPlayback final progress save", () => {
  it("sends the backgrounding save with keepalive", async () => {
    const original = Object.getOwnPropertyDescriptor(document, "visibilityState");
    const { container } = renderPlayer({ streamUrl: DIRECT_URL, hlsUrl: undefined });
    const video = container.querySelector("video")!;
    setMedia(video, 300, 6000);
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    try {
      act(() => {
        document.dispatchEvent(new Event("visibilitychange"));
      });
      await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalled());
      const call = progressApi.saveVideoProgress.mock.calls.at(-1)!;
      expect(call[0]).toMatchObject({ positionSeconds: 300 });
      expect(call[1]).toEqual({ keepalive: true });
    } finally {
      if (original === undefined) delete (document as { visibilityState?: unknown }).visibilityState;
      else Object.defineProperty(document, "visibilityState", original);
    }
  });
});

describe("VideoPlayback resume after a track switch", () => {
  it("shows the blocked-playback hint when the resumed play() is refused", async () => {
    renderPlayer({ audioTracks: [{ index: 1, default: true }, { index: 2 }] });
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8"));
    const video = containerVideo();
    Object.defineProperty(video, "paused", { configurable: true, get: () => false });
    const play = vi.fn().mockRejectedValue(new DOMException("blocked", "NotAllowedError"));
    video.play = play as unknown as HTMLVideoElement["play"];

    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Track 2" }));
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/films/a-film/2/index.m3u8"));
    const current = hls.instances.at(-1)!;
    act(() => {
      current.emit("manifestParsed");
    });
    await act(async () => {});

    expect(screen.getByText(PLAY_BLOCKED_HINT)).toBeTruthy();
  });

  function containerVideo(): HTMLVideoElement {
    const video = document.querySelector("video");
    if (video === null) throw new Error("player video element missing");
    return video;
  }
});
