import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import styles from "../../src/ui/VideoPlayerSurface.module.css";

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

const DIRECT_URL = "/api/video-stream/films/a-film";

type PlayerProps = Partial<React.ComponentProps<typeof VideoPlayback>>;

function playerElement(props: PlayerProps = {}) {
  return (
    <VideoPlayback
      libraryId="films"
      itemId="a-film"
      title="A film"
      mediaRevision="r1"
      streamUrl={DIRECT_URL}
      hlsUrl={undefined}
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

function playingVideo(container: HTMLElement, initialPaused = false) {
  const video = container.querySelector("video")!;
  let paused = initialPaused;
  const play = vi.fn(() => {
    paused = false;
    return Promise.resolve();
  });
  const pause = vi.fn(() => {
    paused = true;
  });
  Object.defineProperty(video, "paused", { configurable: true, get: () => paused });
  video.play = play as unknown as HTMLVideoElement["play"];
  video.pause = pause as unknown as HTMLVideoElement["pause"];
  return { video, play, pause };
}

function advance(ms: number) {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

function isIdle(container: HTMLElement): boolean {
  const idleClass = styles.idle ?? "";
  return idleClass !== "" && (container.firstElementChild as HTMLElement).className.split(/\s+/).includes(idleClass);
}

const subtitleTracks = [{ index: 3, language: "spa", text: true }];

beforeEach(() => {
  vi.useFakeTimers();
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
  vi.useRealTimers();
});

describe("VideoPlayback control visibility", () => {
  it("hides controls during normal playback and keeps them while paused", () => {
    const playing = renderPlayer();
    playingVideo(playing.container);
    advance(2900);
    expect(isIdle(playing.container)).toBe(false);
    advance(200);
    expect(isIdle(playing.container)).toBe(true);
    cleanup();

    const paused = renderPlayer();
    playingVideo(paused.container, true);
    advance(10_000);
    expect(isIdle(paused.container)).toBe(false);
  });

  it("keeps controls visible while a menu is open and waits three seconds after it closes", () => {
    const { container } = renderPlayer({ subtitleTracks });
    playingVideo(container);
    const trigger = screen.getByRole("button", { name: "Subtitles" });

    fireEvent.click(trigger);
    expect(screen.getByRole("menu")).toBeTruthy();
    advance(10_000);
    expect(isIdle(container)).toBe(false);

    fireEvent.click(trigger);
    expect(screen.queryByRole("menu")).toBeNull();
    advance(2900);
    expect(isIdle(container)).toBe(false);
    advance(200);
    expect(isIdle(container)).toBe(true);
  });

  it("keeps controls visible while a menu tooltip is open and restarts when it closes", () => {
    const { container } = renderPlayer({ subtitleTracks });
    playingVideo(container);
    const trigger = screen.getByRole("button", { name: "Subtitles" });

    fireEvent.mouseEnter(trigger);
    expect(screen.getByRole("tooltip")).toBeTruthy();
    advance(10_000);
    expect(isIdle(container)).toBe(false);

    fireEvent.mouseLeave(trigger);
    expect(screen.queryByRole("tooltip")).toBeNull();
    advance(2900);
    expect(isIdle(container)).toBe(false);
    advance(200);
    expect(isIdle(container)).toBe(true);
  });

  it("keeps controls visible while the settings sheet is open and restarts when it closes", () => {
    const { container } = renderPlayer();
    playingVideo(container);
    const settings = screen.getByRole("button", { name: "Playback settings" });

    fireEvent.pointerDown(settings);
    fireEvent.click(settings);
    expect(screen.getByRole("dialog")).toBeTruthy();
    advance(10_000);
    expect(isIdle(container)).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    advance(2900);
    expect(isIdle(container)).toBe(false);
    advance(200);
    expect(isIdle(container)).toBe(true);
  });

  it("keeps controls visible while keyboard focus is inside the controls", () => {
    const { container } = renderPlayer();
    playingVideo(container);
    const outside = document.createElement("button");
    outside.textContent = "Outside";
    document.body.appendChild(outside);
    const back = screen.getByRole("button", { name: "Back" });

    back.focus();
    advance(10_000);
    expect(isIdle(container)).toBe(false);

    outside.focus();
    advance(2900);
    expect(isIdle(container)).toBe(false);
    advance(200);
    expect(isIdle(container)).toBe(true);
    outside.remove();
  });

  it("does not hold controls for mouse focus on a control", () => {
    const { container } = renderPlayer();
    playingVideo(container);
    const back = screen.getByRole("button", { name: "Back" });

    fireEvent.pointerDown(document.body);
    back.focus();
    advance(3000);
    expect(isIdle(container)).toBe(true);
  });

  it("restarts the full three seconds when the controls are woken before the first hide", () => {
    const { container } = renderPlayer();
    playingVideo(container);

    advance(2500);
    fireEvent.pointerMove(container.firstElementChild as HTMLElement);
    advance(600);
    expect(isIdle(container)).toBe(false);
    advance(2300);
    expect(isIdle(container)).toBe(false);
    advance(200);
    expect(isIdle(container)).toBe(true);
  });

  it("closes an open menu on a tap outside without playing or pausing the video", () => {
    const { container } = renderPlayer({ subtitleTracks });
    const { video, play, pause } = playingVideo(container);
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menu")).toBeTruthy();

    fireEvent.pointerDown(video);
    fireEvent.mouseDown(video);
    fireEvent.click(video);

    expect(screen.queryByRole("menu")).toBeNull();
    expect(play).not.toHaveBeenCalled();
    expect(pause).not.toHaveBeenCalled();
  });

  it("still toggles playback on an ordinary tap when no menu is open", () => {
    const { container } = renderPlayer({ subtitleTracks });
    const { video, pause } = playingVideo(container);

    fireEvent.pointerDown(video);
    fireEvent.mouseDown(video);
    fireEvent.click(video);

    expect(pause).toHaveBeenCalledTimes(1);
  });
});
