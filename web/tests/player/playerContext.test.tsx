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
});
