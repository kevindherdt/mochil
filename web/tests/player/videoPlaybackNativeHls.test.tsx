import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.reject(new Error("hls.js not available on this browser")),
  nativeHlsSupport: () => true,
}));

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

const originalCurrentTime = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, "currentTime");

let currentTimeValue = 0;
const currentTimeWrites: number[] = [];

beforeEach(() => {
  currentTimeValue = 0;
  currentTimeWrites.length = 0;
  Object.defineProperty(HTMLMediaElement.prototype, "currentTime", {
    configurable: true,
    get: () => currentTimeValue,
    set: (value: number) => {
      currentTimeValue = value;
      currentTimeWrites.push(value);
    },
  });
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
  if (originalCurrentTime === undefined) {
    delete (HTMLMediaElement.prototype as { currentTime?: unknown }).currentTime;
  } else {
    Object.defineProperty(HTMLMediaElement.prototype, "currentTime", originalCurrentTime);
  }
});

function renderPlayer(props: Partial<React.ComponentProps<typeof VideoPlayback>> = {}) {
  return render(
    <VideoPlayback
      libraryId="films"
      itemId="a-film"
      title="A film"
      mediaRevision="r1"
      streamUrl={undefined}
      hlsUrl="/api/video-hls/films/a-film/1/index.m3u8"
      positionSeconds={1200}
      durationSeconds={6000}
      audioTracks={[]}
      subtitleTracks={[]}
      onBack={() => {}}
      onOpenDetail={() => {}}
      {...props}
    />,
  );
}

describe("VideoPlayback native HLS attach", () => {
  it("assigns src only, waits for loadedmetadata, then applies the resume position once", async () => {
    const { container } = renderPlayer();
    await act(async () => {});
    const video = container.querySelector("video")!;

    expect(video.getAttribute("src")).toBe("/api/video-hls/films/a-film/1/index.m3u8");
    expect(currentTimeWrites).toEqual([]);
    expect(currentTimeValue).toBe(0);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(currentTimeValue).toBe(1200);
    expect(currentTimeWrites).toEqual([1200]);

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(currentTimeWrites).toEqual([1200]);
  });

  it("applies the switch position and resumes after loadedmetadata when a track switch was in flight", async () => {
    const { container } = renderPlayer({
      audioTracks: [
        { index: 1, default: true },
        { index: 2 },
      ],
    });
    await act(async () => {});
    const video = container.querySelector("video")!;
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    const play = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(video, "paused", { configurable: true, get: () => false });
    video.play = play as unknown as HTMLVideoElement["play"];
    video.currentTime = 420;
    currentTimeWrites.length = 0;

    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Track 2" }));
    await act(async () => {});

    expect(video.getAttribute("src")).toBe("/api/video-hls/films/a-film/2/index.m3u8");
    expect(currentTimeWrites).toEqual([]);
    expect(play).not.toHaveBeenCalled();

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(currentTimeWrites).toEqual([420]);
    expect(play).toHaveBeenCalledTimes(1);
  });

  it("removes the pending loadedmetadata start listener when the player unmounts", async () => {
    const { container, unmount } = renderPlayer();
    await act(async () => {});
    const video = container.querySelector("video")!;
    unmount();

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(currentTimeWrites).toEqual([]);
  });
});
