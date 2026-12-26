import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.reject(new Error("not needed for DirectPlay")),
  nativeHlsSupport: () => false,
}));

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

const BLOCKED_HINT = "This browser blocked playback. Tap play again.";

function renderPlayer() {
  return render(
    <VideoPlayback
      libraryId="films"
      itemId="a-film"
      title="A film"
      mediaRevision="r1"
      streamUrl="/api/video-stream/films/a-film"
      hlsUrl={undefined}
      positionSeconds={0}
      durationSeconds={6000}
      audioTracks={[]}
      subtitleTracks={[]}
      onBack={() => {}}
      onOpenDetail={() => {}}
    />,
  );
}

function stubVideo(video: HTMLVideoElement, play: ReturnType<typeof vi.fn>) {
  Object.defineProperty(video, "paused", { configurable: true, get: () => true });
  video.play = play as unknown as HTMLVideoElement["play"];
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
});

afterEach(() => {
  cleanup();
  vi.clearAllTimers();
});

describe("VideoPlayback play() rejection handling", () => {
  it("shows a non-fatal hint on NotAllowedError and keeps the player intact until playback starts", async () => {
    const play = vi.fn();
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    stubVideo(video, play);
    play.mockRejectedValueOnce(new DOMException("autoplay blocked", "NotAllowedError"));

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await act(async () => {});

    expect(screen.getByText(BLOCKED_HINT)).toBeTruthy();
    expect(container.querySelector("video")).toBe(video);
    expect(screen.queryByText("Back to the film")).toBeNull();
    expect(screen.getByRole("button", { name: "Play" })).toBeTruthy();

    play.mockResolvedValueOnce(undefined);
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await act(async () => {});
    act(() => {
      video.dispatchEvent(new Event("playing"));
    });

    expect(play).toHaveBeenCalledTimes(2);
    expect(screen.queryByText(BLOCKED_HINT)).toBeNull();
    expect(screen.getByRole("button", { name: "Pause" })).toBeTruthy();
    expect(container.querySelector("video")).toBe(video);
  });

  it.each(["AbortError", "NotSupportedError"])(
    "ignores a transient %s rejection without a hint or the fatal error screen",
    async (name) => {
      const play = vi.fn().mockRejectedValue(new DOMException("interrupted", name));
      const { container } = renderPlayer();
      const video = container.querySelector("video")!;
      stubVideo(video, play);

      fireEvent.click(screen.getByRole("button", { name: "Play" }));
      await act(async () => {});

      expect(play).toHaveBeenCalledTimes(1);
      expect(screen.queryByText(BLOCKED_HINT)).toBeNull();
      expect(screen.queryByText("Back to the film")).toBeNull();
      expect(container.querySelector("video")).toBe(video);
      expect(screen.getByRole("button", { name: "Play" })).toBeTruthy();
    },
  );
});

describe("VideoPlayback readiness events", () => {
  it("clears the Opening… state on loadeddata", () => {
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    expect(screen.getByText("Opening…")).toBeTruthy();

    act(() => {
      video.dispatchEvent(new Event("loadeddata"));
    });

    expect(screen.queryByText("Opening…")).toBeNull();
    // Ready but not playing: the centre play button appears alongside the transport.
    expect(screen.getAllByRole("button", { name: "Play" }).length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
  });

  it("clears the Opening… state and flips the controls to playing on the playing event", () => {
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    expect(screen.getByText("Opening…")).toBeTruthy();

    act(() => {
      video.dispatchEvent(new Event("playing"));
    });

    expect(screen.queryByText("Opening…")).toBeNull();
    expect(screen.getByRole("button", { name: "Pause" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Play" })).toBeNull();
  });
});
