import { useEffect } from "react";
import { act, cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  PlayerProvider,
  usePlayer,
  type NowPlayingTrack,
} from "../../src/features/player/PlayerContext";

vi.mock("../../src/features/library/api/videoProgress", () => ({
  fetchVideoProgress: vi.fn(() =>
    Promise.resolve({ position_seconds: 0, duration_seconds: 6000, revision: 0 }),
  ),
  saveVideoProgress: vi.fn(() => Promise.resolve()),
  saveVideoSeek: vi.fn(() => Promise.resolve()),
}));

class FakeMediaMetadata {
  title: string;
  artist: string;
  artwork: MediaImage[];
  constructor(init: MediaMetadataInit = {}) {
    this.title = init.title ?? "";
    this.artist = init.artist ?? "";
    this.artwork = init.artwork ?? [];
  }
}

class FakeMediaSession {
  metadata: MediaMetadata | null = null;
  playbackState: MediaSessionPlaybackState = "none";
  handlers = new Map<MediaSessionAction, MediaSessionActionHandler>();
  setActionHandler = vi.fn((action: MediaSessionAction, handler: MediaSessionActionHandler | null) => {
    if (handler === null) this.handlers.delete(action);
    else this.handlers.set(action, handler);
  });
}

function track(): NowPlayingTrack {
  return {
    id: "ep1",
    libraryId: "podcasts",
    title: "Episode One",
    subtitle: "The Show",
    coverUrl: "/cover/ep1.jpg",
    streamUrl: "/stream/ep1",
  };
}

function json(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

function setMedia(element: HTMLMediaElement, currentTime: number, duration: number): void {
  Object.defineProperty(element, "currentTime", { configurable: true, writable: true, value: currentTime });
  Object.defineProperty(element, "duration", { configurable: true, writable: true, value: duration });
}

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

let session: FakeMediaSession;
let originalMediaSession: PropertyDescriptor | undefined;
const playTargets: HTMLMediaElement[] = [];
const pauseTargets: HTMLMediaElement[] = [];

beforeEach(() => {
  vi.stubGlobal("fetch", vi.fn(async () => json({
    library_id: "podcasts",
    item_id: "ep1",
    position_seconds: 75,
    duration_seconds: 300,
    revision: 1,
  })));
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(function (this: HTMLMediaElement) {
    playTargets.push(this);
    return Promise.resolve();
  });
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(function (this: HTMLMediaElement) {
    pauseTargets.push(this);
  });
  originalMediaSession = Object.getOwnPropertyDescriptor(navigator, "mediaSession");
  session = new FakeMediaSession();
  Object.defineProperty(navigator, "mediaSession", { configurable: true, value: session });
  vi.stubGlobal("MediaMetadata", FakeMediaMetadata);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  if (originalMediaSession) Object.defineProperty(navigator, "mediaSession", originalMediaSession);
  else Reflect.deleteProperty(navigator, "mediaSession");
  playTargets.length = 0;
  pauseTargets.length = 0;
});

interface PlayerListener {
  (player: ReturnType<typeof usePlayer>): void;
}

function Probe({ onPlayer }: { onPlayer: PlayerListener }) {
  const player = usePlayer();
  useEffect(() => {
    onPlayer(player);
  }, [onPlayer, player]);
  return null;
}

function Harness({ videoOpen, onPlayer }: { videoOpen: boolean; onPlayer: PlayerListener }) {
  return (
    <PlayerProvider>
      <Probe onPlayer={onPlayer} />
      {videoOpen ? (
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
        />
      ) : null}
    </PlayerProvider>
  );
}

function trackedTime(video: HTMLVideoElement, initial = 0) {
  let time = initial;
  Object.defineProperty(video, "currentTime", {
    configurable: true,
    get: () => time,
    set: (value: number) => {
      time = value;
    },
  });
  return {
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

describe("audio yields the media session to an open video player", () => {
  it("pauses audio, saves its position, hands the media session to the video, and restores it paused on close", async () => {
    let player!: ReturnType<typeof usePlayer>;
    const onPlayer: PlayerListener = (next) => {
      player = next;
    };
    const view = render(<Harness videoOpen={false} onPlayer={onPlayer} />);
    const audio = view.container.querySelector("audio")!;
    act(() => player.play(track()));
    setMedia(audio, 75, 300);
    await waitFor(() => expect(session.handlers.has("play")).toBe(true));
    expect(session.metadata?.title).toBe("Episode One");

    playTargets.length = 0;
    pauseTargets.length = 0;
    view.rerender(<Harness videoOpen onPlayer={onPlayer} />);
    const video = view.container.querySelector("video")!;
    setMedia(video, 0, 6000);

    await waitFor(() => expect(session.metadata?.title).toBe("A film"));
    expect(pauseTargets).toContain(audio);
    expect(player.isPlaying).toBe(false);
    const fetchSpy = globalThis.fetch as unknown as ReturnType<typeof vi.fn>;
    await waitFor(() => expect(fetchSpy).toHaveBeenCalled());
    const saves = fetchSpy.mock.calls.filter(([, init]) => (init as RequestInit | undefined)?.method === "PUT");
    expect(saves.length).toBeGreaterThanOrEqual(1);
    expect(JSON.parse(String((saves[0]![1] as RequestInit).body))).toMatchObject({
      position_seconds: 75,
      duration_seconds: 300,
    });
    expect(session.handlers.has("play")).toBe(true);
    expect(session.handlers.has("pause")).toBe(true);
    expect(session.handlers.has("seekto")).toBe(true);

    // A system play command reaches the video, not the podcast.
    playTargets.length = 0;
    act(() => session.handlers.get("play")!({ action: "play" }));
    expect(playTargets).toContain(video);
    expect(playTargets).not.toContain(audio);

    act(() => session.handlers.get("seekto")!({ action: "seekto", seekTime: 120 }));
    expect(video.currentTime).toBe(120);

    pauseTargets.length = 0;
    act(() => session.handlers.get("pause")!({ action: "pause" }));
    expect(pauseTargets).toContain(video);
    expect(pauseTargets).not.toContain(audio);

    // Closing the video returns the handlers without resuming the paused podcast.
    playTargets.length = 0;
    pauseTargets.length = 0;
    act(() => {
      view.rerender(<Harness videoOpen={false} onPlayer={onPlayer} />);
    });
    await waitFor(() => expect(session.metadata?.title).toBe("Episode One"));
    expect(player.isPlaying).toBe(false);
    expect(session.playbackState).toBe("paused");
    expect(session.handlers.has("play")).toBe(true);
    expect(playTargets).not.toContain(audio);

    act(() => session.handlers.get("play")!({ action: "play" }));
    expect(playTargets).toContain(audio);
  });

  it("recovers a failed video on a system play command even when the element still reports not paused", async () => {
    let player!: ReturnType<typeof usePlayer>;
    const onPlayer: PlayerListener = (next) => {
      player = next;
    };
    const view = render(<Harness videoOpen={false} onPlayer={onPlayer} />);
    const audio = view.container.querySelector("audio")!;
    act(() => player.play(track()));
    setMedia(audio, 75, 300);
    await waitFor(() => expect(session.handlers.has("play")).toBe(true));

    view.rerender(<Harness videoOpen onPlayer={onPlayer} />);
    const video = view.container.querySelector("video")!;
    const time = trackedTime(video, 0);
    const srcWrites = trackedSrc(video);
    await waitFor(() => expect(session.metadata?.title).toBe("A film"));
    await waitFor(() => expect(video.getAttribute("src")).toBe("/api/video-stream/films/a-film"));

    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    time.set(320);
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("timeupdate"));
      video.dispatchEvent(new Event("error"));
    });
    await waitFor(() => expect(srcWrites.length).toBe(1));
    // The reload is the one automatic recovery; it starts where the film stopped.
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
      video.dispatchEvent(new Event("playing"));
    });
    await act(async () => {});
    expect(time.get()).toBe(320);

    // A second error after the reload shows the final message, and the element may still report paused=false.
    Object.defineProperty(video, "paused", { configurable: true, get: () => false });
    act(() => {
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(view.container.textContent).toContain("Playback stopped. Try again.");

    playTargets.length = 0;
    act(() => session.handlers.get("play")!({ action: "play" }));
    await act(async () => {});

    expect(srcWrites.length).toBe(2);
    expect(srcWrites.at(-1)).toBe("/api/video-stream/films/a-film");
    expect(playTargets).toContain(video);
    await act(async () => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(time.get()).toBe(320);
  });
});
