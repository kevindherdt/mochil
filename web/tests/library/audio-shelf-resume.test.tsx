import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PlayerProvider, usePlayer } from "../../src/features/player/PlayerContext";
import { MediaShelf } from "../../src/features/library/MediaShelf";
import { AudioGroupTracks } from "../../src/features/library/AudioGroupTracks";
import { toShelfAudioItem } from "../../src/features/library/api/media";

const mocks = vi.hoisted(() => ({
  shelfItems: [
    { id: "ep1", title: "Half Heard", subtitle: "Show", coverUrl: "/c1", streamUrl: "/stream/ep1", positionSeconds: 900 },
    { id: "ep2", title: "Fresh Episode", subtitle: "Show", coverUrl: "/c2", streamUrl: "/stream/ep2" },
    { id: "ep3", title: "Near End", subtitle: "Show", coverUrl: "/c3", streamUrl: "/stream/ep3", positionSeconds: 3595 },
  ],
  groupTracks: [
    { id: "g1", title: "Chapter One", subtitle: "Author", coverUrl: "/g1", streamUrl: "/stream/g1", positionSeconds: 120 },
    { id: "g2", title: "Chapter Two", subtitle: "Author", coverUrl: "/g2", streamUrl: "/stream/g2", positionSeconds: 450 },
  ],
}));

vi.mock("../../src/features/library/useShelfMedia", () => ({
  useShelfMedia: () => ({
    query: { data: mocks.shelfItems, isLoading: false, isError: false },
    hasMore: false,
    loadMore: () => {},
    isLoadingMore: false,
  }),
}));
vi.mock("../../src/features/library/useMediaDetail", () => ({
  useAudioGroupTracks: () => ({ data: mocks.groupTracks, isLoading: false, isError: false }),
}));
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));

function audioElement(container: HTMLElement): HTMLAudioElement {
  return container.querySelector("audio")!;
}

function setMedia(audio: HTMLAudioElement, currentTime: number, duration: number): void {
  Object.defineProperty(audio, "currentTime", { configurable: true, writable: true, value: currentTime });
  Object.defineProperty(audio, "duration", { configurable: true, writable: true, value: duration });
}

function stubSavingFetch(): void {
  let revision = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      revision += 1;
      const body =
        typeof init?.body === "string" ? (JSON.parse(init.body) as Record<string, unknown>) : {};
      return new Response(
        JSON.stringify({
          position_seconds: Number(body.position_seconds ?? 0),
          duration_seconds: Number(body.duration_seconds ?? 3600),
          revision,
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }),
  );
}

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
  stubSavingFetch();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("audio shelf resume positions", () => {
  it("keeps positionSeconds on the mapped audio shelf item", () => {
    const item = toShelfAudioItem({
      id: "ep1",
      title: "Episode",
      duration_seconds: 3600,
      progress: { position_seconds: 900, duration_seconds: 3600 },
    } as never);
    expect(item.positionSeconds).toBe(900);
    expect(item.progress).toBeCloseTo(0.25);
  });

  it("does not carry a resume position for a finished audio item", () => {
    const item = toShelfAudioItem({
      id: "ep1",
      title: "Episode",
      duration_seconds: 3600,
      progress: { position_seconds: 3540, duration_seconds: 3600 },
    } as never);
    expect(item.finished).toBe(true);
    expect(item.positionSeconds).toBeUndefined();
  });

  it("resumes a podcast episode at its saved position when tapped on the shelf", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
        <MediaShelf libraryId="podcasts" kind="podcasts" source="audio" card="music" q="" layout="list" noun="episodes" />
      </PlayerProvider>,
    );
    fireEvent.click(screen.getByText("Half Heard"));
    expect(player.track?.id).toBe("ep1");
    expect(player.track?.startAt).toBe(900);

    const audio = audioElement(container);
    setMedia(audio, 0, 3600);
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(900);
  });

  it("respects the tail guard from a shelf item and starts a fresh item at 0", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
        <MediaShelf libraryId="podcasts" kind="podcasts" source="audio" card="music" q="" layout="list" noun="episodes" />
      </PlayerProvider>,
    );
    const audio = audioElement(container);
    setMedia(audio, 0, 3600);

    fireEvent.click(screen.getByText("Near End"));
    expect(player.track?.startAt).toBe(3595);
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(0);

    fireEvent.click(screen.getByText("Fresh Episode"));
    expect(player.track?.id).toBe("ep2");
    expect(player.track?.startAt).toBeUndefined();
    setMedia(audio, 0, 3600);
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(0);
  });

  it("keeps the current position when the already-playing shelf item is tapped again", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
        <MediaShelf libraryId="podcasts" kind="podcasts" source="audio" card="music" q="" layout="list" noun="episodes" />
      </PlayerProvider>,
    );
    const audio = audioElement(container);
    setMedia(audio, 0, 3600);
    fireEvent.click(screen.getByText("Half Heard"));
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(900);

    setMedia(audio, 930, 3600);
    act(() => {
      audio.dispatchEvent(new Event("timeupdate"));
    });
    expect(player.position).toBe(930);

    fireEvent.click(screen.getByText("Half Heard"));
    expect(player.track?.id).toBe("ep1");
    expect(audio.currentTime).toBe(930);
    expect(player.position).toBe(930);
  });

  it("resumes a track tapped in a group tracklist at its own saved position", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
        <AudioGroupTracks
          libraryId="audiobooks"
          kind="audiobooks"
          groupType="series"
          groupId="s1"
          layout="list"
          onBack={() => {}}
          groupName="Series"
        />
      </PlayerProvider>,
    );
    const audio = audioElement(container);
    setMedia(audio, 0, 3600);

    fireEvent.click(screen.getByText("Chapter Two"));
    expect(player.track?.id).toBe("g2");
    expect(player.track?.startAt).toBe(450);
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(450);
  });

  it("applies each track's own saved position as a group queue advances", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <Probe />
        <AudioGroupTracks
          libraryId="audiobooks"
          kind="audiobooks"
          groupType="series"
          groupId="s1"
          layout="list"
          onBack={() => {}}
          groupName="Series"
        />
      </PlayerProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: /Play all/ }));
    expect(player.track?.id).toBe("g1");
    const audio = audioElement(container);
    setMedia(audio, 0, 3600);
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(120);

    act(() => {
      audio.dispatchEvent(new Event("ended"));
    });
    expect(player.track?.id).toBe("g2");
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(450);
  });
});
