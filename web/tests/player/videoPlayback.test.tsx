import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "../../src/lib/http";

// hls.js is a browser bundle; the player only uses this small surface.
const hls = vi.hoisted(() => {
  const handlers: Record<string, ((event: string, data: unknown) => void)[]> = {};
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
    attachMedia = vi.fn();
    loadSource = vi.fn();
    destroy = vi.fn();
    on(event: string, listener: (event: string, data: unknown) => void) {
      (handlers[event] ??= []).push(listener);
    }
  }
  return { handlers, FakeHls };
});

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.resolve(hls.FakeHls),
  nativeHlsSupport: () => false,
}));

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

function renderPlayer(props: Partial<React.ComponentProps<typeof VideoPlayback>> = {}) {
  return render(
    <VideoPlayback
      libraryId="films"
      itemId="a-film"
      title="A film"
      mediaRevision="r1"
      streamUrl={undefined}
      hlsUrl="/api/video-hls/films/a-film/index.m3u8"
      positionSeconds={0}
      durationSeconds={6000}
      audioTracks={[]}
      subtitleTracks={[]}
      onBack={() => {}}
      onOpenDetail={() => {}}
      {...props}
    />,
  );
}

function setMedia(video: HTMLVideoElement, position: number, duration: number) {
  Object.defineProperty(video, "duration", { configurable: true, value: duration });
  Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: position });
}

beforeEach(() => {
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
  hls.handlers.error = [];
  hls.handlers.fragLoaded = [];
});

afterEach(() => {
  cleanup();
  vi.clearAllTimers();
});

describe("VideoPlayback progress", () => {
  it("sends a stop beacon for the HLS playlist when the player unmounts", () => {
    const original = Object.getOwnPropertyDescriptor(window.navigator, "sendBeacon");
    const sendBeacon = vi.fn(() => true);
    Object.defineProperty(window.navigator, "sendBeacon", { configurable: true, value: sendBeacon });
    try {
      const { unmount } = renderPlayer({ hlsUrl: "/api/video-hls/films/a-film/index.m3u8" });
      expect(sendBeacon).not.toHaveBeenCalled();
      unmount();
      expect(sendBeacon).toHaveBeenCalledWith("/api/video-hls/films/a-film/index.m3u8");
    } finally {
      if (original === undefined) delete (window.navigator as { sendBeacon?: unknown }).sendBeacon;
      else Object.defineProperty(window.navigator, "sendBeacon", original);
    }
  });

  it("does not send a stop beacon for a direct stream", () => {
    const original = Object.getOwnPropertyDescriptor(window.navigator, "sendBeacon");
    const sendBeacon = vi.fn(() => true);
    Object.defineProperty(window.navigator, "sendBeacon", { configurable: true, value: sendBeacon });
    try {
      const { unmount } = renderPlayer({
        streamUrl: "/videos/films/a-film/stream.mp4",
        hlsUrl: "/api/video-hls/films/a-film/index.m3u8",
      });
      unmount();
      expect(sendBeacon).not.toHaveBeenCalled();
    } finally {
      if (original === undefined) delete (window.navigator as { sendBeacon?: unknown }).sendBeacon;
      else Object.defineProperty(window.navigator, "sendBeacon", original);
    }
  });

  it("does not turn a conflict against newer server progress into an explicit seek", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 3000,
      duration_seconds: 6000,
      revision: 2,
    });
    const { container } = renderPlayer({ positionSeconds: 1000 });
    const video = container.querySelector("video")!;
    setMedia(video, 1010, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalled());
    await act(async () => {});
    expect(progressApi.saveVideoProgress).toHaveBeenCalledWith(
      expect.objectContaining({ positionSeconds: 1010 }),
    );
    expect(progressApi.saveVideoSeek).not.toHaveBeenCalled();
  });

  it("does not overwrite newer server progress when a local rewind conflicts with it", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 3000,
      duration_seconds: 6000,
      revision: 2,
    });
    const { container } = renderPlayer({ positionSeconds: 1000 });
    const video = container.querySelector("video")!;
    setMedia(video, 985, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalled());
    await act(async () => {});
    expect(progressApi.fetchVideoProgress).toHaveBeenCalled();
    expect(progressApi.saveVideoSeek).not.toHaveBeenCalled();
  });

  it("still saves a local rewind as an explicit seek against the revision it read", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 1200,
      duration_seconds: 6000,
      revision: 4,
    });
    const { container } = renderPlayer({ positionSeconds: 1200 });
    const video = container.querySelector("video")!;
    setMedia(video, 900, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() =>
      expect(progressApi.saveVideoSeek).toHaveBeenCalledWith(
        expect.objectContaining({ positionSeconds: 900 }),
        4,
      ),
    );
  });

  it("tracks the last server-confirmed position across successful checkpoints", async () => {
    const { container } = renderPlayer({ positionSeconds: 1000 });
    const video = container.querySelector("video")!;
    setMedia(video, 1100, 6000);
    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalledTimes(1));

    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 1100,
      duration_seconds: 6000,
      revision: 5,
    });
    setMedia(video, 900, 6000);
    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() =>
      expect(progressApi.saveVideoSeek).toHaveBeenCalledWith(
        expect.objectContaining({ positionSeconds: 900 }),
        5,
      ),
    );
  });

  it("saves reopening a finished film from zero as a deliberate restart", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 6000,
      duration_seconds: 6000,
      revision: 3,
    });
    const { container } = renderPlayer({ positionSeconds: 6000, durationSeconds: 6000 });
    const video = container.querySelector("video")!;
    setMedia(video, 30, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() =>
      expect(progressApi.saveVideoSeek).toHaveBeenCalledWith(
        expect.objectContaining({ positionSeconds: 30 }),
        3,
      ),
    );
  });

  it("saves a near-end film reopened from zero as a deliberate restart", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 5995,
      duration_seconds: 6000,
      revision: 3,
    });
    const { container } = renderPlayer({ positionSeconds: 5995, durationSeconds: 6000 });
    const video = container.querySelector("video")!;
    setMedia(video, 40, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() =>
      expect(progressApi.saveVideoSeek).toHaveBeenCalledWith(
        expect.objectContaining({ positionSeconds: 40 }),
        3,
      ),
    );
  });

  it("restarts from zero while the server still holds old progress", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 1200,
      duration_seconds: 6000,
      revision: 7,
    });
    const { container } = renderPlayer({
      positionSeconds: 0,
      serverPositionSeconds: 1200,
      durationSeconds: 6000,
    });
    const video = container.querySelector("video")!;
    setMedia(video, 300, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() =>
      expect(progressApi.saveVideoSeek).toHaveBeenCalledWith(
        expect.objectContaining({ positionSeconds: 300 }),
        7,
      ),
    );
  });

  it("does not overwrite a concurrent advance when restarting from zero", async () => {
    progressApi.saveVideoProgress.mockRejectedValue(
      new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
    );
    progressApi.fetchVideoProgress.mockResolvedValue({
      position_seconds: 3000,
      duration_seconds: 6000,
      revision: 9,
    });
    const { container } = renderPlayer({
      positionSeconds: 0,
      serverPositionSeconds: 1200,
      durationSeconds: 6000,
    });
    const video = container.querySelector("video")!;
    setMedia(video, 300, 6000);

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(progressApi.saveVideoProgress).toHaveBeenCalled());
    await waitFor(() => expect(progressApi.fetchVideoProgress).toHaveBeenCalled());
    await act(async () => {});
    expect(progressApi.saveVideoSeek).not.toHaveBeenCalled();
  });
});

describe("VideoPlayback DirectPlay", () => {
  it("applies the saved resume position once direct-stream metadata is available", () => {
    const { container } = renderPlayer({
      streamUrl: "/api/video-stream/films/a-film",
      hlsUrl: undefined,
      positionSeconds: 1200,
      durationSeconds: 6000,
    });
    const video = container.querySelector("video")!;
    Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: 0 });
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(video.currentTime).toBe(1200);
  });

  it("hides the audio-track menu because DirectPlay cannot switch tracks", () => {
    renderPlayer({
      streamUrl: "/api/video-stream/films/a-film",
      hlsUrl: undefined,
      audioTracks: [
        { index: 0, default: true },
        { index: 1 },
      ],
    });
    expect(screen.queryByRole("button", { name: "Audio track" })).toBeNull();
  });
});
