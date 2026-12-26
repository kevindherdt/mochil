import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const hls = vi.hoisted(() => {
  const sources: string[] = [];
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
    on(event: string, listener: (event: string, data: unknown) => void) {
      (this.handlers[event] ??= []).push(listener);
      if (event === "mediaAttached" && this.attached) listener(event, {});
    }
  }
  return { sources, FakeHls };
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

beforeEach(() => {
  hls.sources.length = 0;
  progressApi.fetchVideoProgress.mockReset();
  progressApi.saveVideoProgress.mockReset();
  progressApi.saveVideoSeek.mockReset();
  progressApi.fetchVideoProgress.mockResolvedValue({ position_seconds: 0, duration_seconds: 6000, revision: 0 });
  progressApi.saveVideoProgress.mockResolvedValue(undefined);
  progressApi.saveVideoSeek.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("VideoPlayback versions", () => {
  it("appends an encoded source to the HLS URL and uses it for the stop beacon", async () => {
    const original = Object.getOwnPropertyDescriptor(window.navigator, "sendBeacon");
    const sendBeacon = vi.fn(() => true);
    Object.defineProperty(window.navigator, "sendBeacon", { configurable: true, value: sendBeacon });
    try {
      const { unmount } = renderPlayer({
        sourceId: "src 1080",
        audioTracks: [{ index: 1, default: true }],
      });
      const expected = "/api/video-hls/films/a-film/1/index.m3u8?source=src%201080";
      await waitFor(() => expect(hls.sources).toContain(expected));
      unmount();
      expect(sendBeacon).toHaveBeenCalledWith(expected);
    } finally {
      if (original === undefined) delete (window.navigator as { sendBeacon?: unknown }).sendBeacon;
      else Object.defineProperty(window.navigator, "sendBeacon", original);
    }
  });

  it("preserves an existing query when appending source to hlsUrl and direct streamUrl", async () => {
    renderPlayer({
      hlsUrl: "/api/video-hls/films/a-film/1/index.m3u8?token=abc",
      sourceId: "src-1080",
    });
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8?token=abc&source=src-1080"),
    );
    cleanup();

    const { container } = renderPlayer({
      streamUrl: "/api/video-stream/films/a-film?existing=1",
      hlsUrl: undefined,
      sourceId: "src-1080",
    });
    const video = container.querySelector("video")!;
    expect(video.getAttribute("src")).toBe("/api/video-stream/films/a-film?existing=1&source=src-1080");
  });

  it("keeps the chosen source across an audio-track switch", async () => {
    renderPlayer({
      sourceId: "src-1080",
      audioTracks: [
        { index: 1, default: true },
        { index: 2 },
      ],
    });
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8?source=src-1080"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Track 2" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/a-film/2/index.m3u8?source=src-1080"),
    );
  });

  it("switches versions mid-play and stops the previous source URL", async () => {
    const original = Object.getOwnPropertyDescriptor(window.navigator, "sendBeacon");
    const sendBeacon = vi.fn(() => true);
    Object.defineProperty(window.navigator, "sendBeacon", { configurable: true, value: sendBeacon });
    try {
      renderPlayer({
        sourceId: "src-a",
        versions: [
          { id: "src-a", label: "Version A" },
          { id: "src-b", label: "Version B" },
        ],
        audioTracks: [{ index: 1, default: true }],
      });
      await waitFor(() =>
        expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8?source=src-a"),
      );
      fireEvent.click(screen.getByRole("button", { name: "Version" }));
      fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
      await waitFor(() =>
        expect(hls.sources).toContain("/api/video-hls/films/a-film/1/index.m3u8?source=src-b"),
      );
      expect(sendBeacon).toHaveBeenCalledWith("/api/video-hls/films/a-film/1/index.m3u8?source=src-a");
    } finally {
      if (original === undefined) delete (window.navigator as { sendBeacon?: unknown }).sendBeacon;
      else Object.defineProperty(window.navigator, "sendBeacon", original);
    }
  });
});
