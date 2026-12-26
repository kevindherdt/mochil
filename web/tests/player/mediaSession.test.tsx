import { act, cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PlayerProvider, usePlayer, type NowPlayingTrack } from "../../src/features/player/PlayerContext";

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

function track(id: string, extra: Partial<NowPlayingTrack> = {}): NowPlayingTrack {
  return {
    id,
    libraryId: "podcasts",
    title: `Title ${id}`,
    subtitle: `Show ${id}`,
    coverUrl: `/cover/${id}.jpg`,
    streamUrl: `/stream/${id}`,
    ...extra,
  };
}

function renderPlayer() {
  let player!: ReturnType<typeof usePlayer>;
  function Probe() {
    player = usePlayer();
    return null;
  }
  const result = render(
    <PlayerProvider>
      <Probe />
    </PlayerProvider>,
  );
  return { player: () => player, ...result };
}

let session: FakeMediaSession;
let originalMediaSession: PropertyDescriptor | undefined;

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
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
});

describe("global player MediaSession", () => {
  it("publishes title, subtitle as artist, artwork and playbackState, then follows pause and resume", () => {
    const { player } = renderPlayer();
    act(() => player().play(track("ep1", { title: "Episode One", subtitle: "The Show", coverUrl: "/cover/ep1.jpg" })));

    expect(session.metadata?.title).toBe("Episode One");
    expect(session.metadata?.artist).toBe("The Show");
    expect(session.metadata?.artwork).toEqual([{ src: "/cover/ep1.jpg" }]);
    expect(session.playbackState).toBe("playing");

    act(() => player().togglePlay());
    expect(player().isPlaying).toBe(false);
    expect(session.playbackState).toBe("paused");

    act(() => player().togglePlay());
    expect(player().isPlaying).toBe(true);
    expect(session.playbackState).toBe("playing");
  });

  it("registers transport handlers that drive the existing player controls", () => {
    const { player, container } = renderPlayer();
    const audio = container.querySelector("audio")!;
    Object.defineProperty(audio, "duration", { configurable: true, writable: true, value: 300 });
    Object.defineProperty(audio, "currentTime", { configurable: true, writable: true, value: 100 });

    act(() => player().playQueue([track("a"), track("b"), track("c")], 1));

    for (const action of ["play", "pause", "seekbackward", "seekforward", "seekto", "nexttrack", "previoustrack"] as const) {
      expect(session.handlers.has(action), `${action} handler missing`).toBe(true);
    }

    act(() => session.handlers.get("seekforward")!({ action: "seekforward" }));
    expect(audio.currentTime).toBe(115);
    act(() => session.handlers.get("seekbackward")!({ action: "seekbackward" }));
    expect(audio.currentTime).toBe(100);

    act(() => session.handlers.get("seekto")!({ action: "seekto", seekTime: 240 }));
    expect(audio.currentTime).toBe(240);
    act(() => session.handlers.get("seekto")!({ action: "seekto", seekTime: 999 }));
    expect(audio.currentTime).toBe(300);
    act(() => session.handlers.get("seekto")!({ action: "seekto", seekTime: -20 }));
    expect(audio.currentTime).toBe(0);

    act(() => session.handlers.get("pause")!({ action: "pause" }));
    expect(player().isPlaying).toBe(false);
    expect(session.playbackState).toBe("paused");
    act(() => session.handlers.get("play")!({ action: "play" }));
    expect(player().isPlaying).toBe(true);
    expect(session.playbackState).toBe("playing");

    act(() => session.handlers.get("nexttrack")!({ action: "nexttrack" }));
    expect(player().track?.id).toBe("c");
    act(() => session.handlers.get("previoustrack")!({ action: "previoustrack" }));
    expect(player().track?.id).toBe("b");
  });

  it("registers nexttrack and previoustrack only when the queue has them", () => {
    const { player } = renderPlayer();

    act(() => player().play(track("solo")));
    expect(session.handlers.has("play")).toBe(true);
    expect(session.handlers.has("pause")).toBe(true);
    expect(session.handlers.has("nexttrack")).toBe(false);
    expect(session.handlers.has("previoustrack")).toBe(false);

    act(() => player().playQueue([track("a"), track("b"), track("c")], 0));
    expect(session.handlers.has("nexttrack")).toBe(true);
    expect(session.handlers.has("previoustrack")).toBe(false);

    act(() => player().playQueue([track("a"), track("b"), track("c")], 2));
    expect(session.handlers.has("nexttrack")).toBe(false);
    expect(session.handlers.has("previoustrack")).toBe(true);
  });

  it("clears metadata, playbackState and handlers on stop", () => {
    const { player } = renderPlayer();
    act(() => player().playQueue([track("a"), track("b")], 0));
    expect(session.metadata).not.toBeNull();
    expect(session.handlers.size).toBeGreaterThan(0);

    act(() => player().stop());
    expect(player().track).toBeUndefined();
    expect(session.metadata).toBeNull();
    expect(session.playbackState).toBe("none");
    expect(session.handlers.size).toBe(0);
  });

  it("survives a missing MediaMetadata constructor and an unsupported action", () => {
    vi.stubGlobal("MediaMetadata", undefined);
    const register = session.setActionHandler.getMockImplementation()!;
    session.setActionHandler = vi.fn((action: MediaSessionAction, handler: MediaSessionActionHandler | null) => {
      if (action === "seekto") throw new TypeError("not every browser has every action");
      register(action, handler);
    });
    const { player } = renderPlayer();
    act(() => player().play(track("a")));
    expect(session.metadata).toBeNull();
    expect(session.playbackState).toBe("playing");
    expect(session.handlers.has("play")).toBe(true);
    expect(session.handlers.has("seekto")).toBe(false);
  });

  it("does nothing when navigator.mediaSession is absent", () => {
    Reflect.deleteProperty(navigator, "mediaSession");
    const { player } = renderPlayer();
    expect(() => act(() => player().play(track("a")))).not.toThrow();
    expect(player().isPlaying).toBe(true);
  });
});
