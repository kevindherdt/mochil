import { act, cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PlayerProvider, usePlayer, usePlayerActions, type NowPlayingTrack } from "../../src/features/player/PlayerContext";

function track(id: string): NowPlayingTrack {
  return { id, libraryId: "music", title: id, subtitle: "", coverUrl: "", streamUrl: `/stream/${id}` };
}

// jsdom implements neither: play() returns undefined instead of a promise, and pause() throws "not implemented".
beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("PlayerContext", () => {
  it("plays a track queued behind a standalone one when the first ends", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    act(() => player.play(track("a")));
    act(() => player.enqueue(track("b")));
    expect(player.track?.id).toBe("a");
    expect(player.hasNext).toBe(true);

    const audio = container.querySelector("audio")!;
    act(() => {
      audio.dispatchEvent(new Event("ended"));
    });
    expect(player.track?.id).toBe("b");
  });

  it("does not re-render a screen that only starts playback when the position moves", () => {
    let actionRenders = 0;
    let player!: ReturnType<typeof usePlayer>;
    function Shelf() {
      usePlayerActions();
      actionRenders += 1;
      return null;
    }
    function Mini() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Shelf />
        <Mini />
      </PlayerProvider>,
    );
    act(() => player.play(track("a")));
    const before = actionRenders;
    const audio = container.querySelector("audio")!;
    for (let second = 1; second <= 8; second += 1) {
      act(() => {
        Object.defineProperty(audio, "currentTime", { configurable: true, value: second });
        audio.dispatchEvent(new Event("timeupdate"));
      });
    }
    expect(player.position).toBe(8);
    expect(actionRenders).toBe(before);
  });

  // "Continue listening" must continue: a tap there used to start the episode from 0:00 while the card claimed it was
  // half heard.
  it("starts a track at its saved position once the stream knows its length", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    act(() => player.play({ ...track("ep"), startAt: 754 }));
    const audio = container.querySelector("audio")!;
    Object.defineProperty(audio, "duration", { configurable: true, value: 3600 });
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(754);
  });

  it("reports a seek as the new position at once, so a released slider does not flash back to the old spot", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    act(() => player.play(track("a")));
    const audio = container.querySelector("audio")!;
    Object.defineProperty(audio, "duration", { configurable: true, value: 300 });
    act(() => player.seekTo(120));
    expect(player.position).toBe(120);
    act(() => player.skip(-15));
    expect(player.position).toBe(105);
  });

  it("keeps the current time and duration when the same queued track is started again", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    const a = track("a");
    act(() => player.playQueue([a], 0));
    const audio = container.querySelector("audio")!;
    Object.defineProperty(audio, "duration", { configurable: true, writable: true, value: 300 });
    Object.defineProperty(audio, "currentTime", { configurable: true, writable: true, value: 120 });
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
      audio.dispatchEvent(new Event("timeupdate"));
    });
    expect(player.duration).toBe(300);
    expect(player.position).toBe(120);

    act(() => player.playQueue([a], 0));
    expect(player.duration).toBe(300);
    expect(audio.currentTime).toBe(120);
    expect(player.position).toBe(120);
  });

  it("keeps the current time and duration when the same standalone track is tapped again", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    const a = track("a");
    act(() => player.play(a));
    const audio = container.querySelector("audio")!;
    Object.defineProperty(audio, "duration", { configurable: true, writable: true, value: 300 });
    Object.defineProperty(audio, "currentTime", { configurable: true, writable: true, value: 120 });
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
      audio.dispatchEvent(new Event("timeupdate"));
    });
    act(() => player.play(a));
    expect(player.duration).toBe(300);
    expect(player.position).toBe(120);
    expect(audio.currentTime).toBe(120);
  });

  it("keeps a same-id track from another library in the queue as a distinct entry", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    const a: NowPlayingTrack = { id: "shared", libraryId: "lib-a", title: "A", subtitle: "", coverUrl: "", streamUrl: "/a" };
    const b: NowPlayingTrack = { id: "shared", libraryId: "lib-b", title: "B", subtitle: "", coverUrl: "", streamUrl: "/b" };
    act(() => player.play(a));
    act(() => player.enqueue(b));
    expect(player.queue.map((item) => item.libraryId)).toEqual(["lib-a", "lib-b"]);
    expect(player.hasNext).toBe(true);

    const audio = container.querySelector("audio")!;
    act(() => {
      audio.dispatchEvent(new Event("ended"));
    });
    expect(player.track?.libraryId).toBe("lib-b");
  });

  it("does not seek to a saved position at the very end, which would only finish the track again", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
      </PlayerProvider>,
    );
    act(() => player.play({ ...track("ep"), startAt: 3599 }));
    const audio = container.querySelector("audio")!;
    Object.defineProperty(audio, "duration", { configurable: true, value: 3600 });
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(0);
  });
});
