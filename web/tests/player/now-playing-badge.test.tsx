import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  PlayerProvider,
  usePlayer,
  usePlayerStatus,
  type NowPlayingTrack,
} from "../../src/features/player/PlayerContext";
import { nowPlayingStateFor } from "../../src/features/player/nowPlaying";
import { BookCard } from "../../src/ui/BookCard";
import { MediaList } from "../../src/ui/MediaList";
import { MusicCard } from "../../src/ui/MusicCard";
import { ContinueListening } from "../../src/features/discover/ContinueListening";
import type { ContinueAudio } from "../../src/features/discover/api/progress";
import { MediaShelf } from "../../src/features/library/MediaShelf";
import { AudioGroupTracks } from "../../src/features/library/AudioGroupTracks";

const mocks = vi.hoisted(() => ({
  shelfItems: [
    { id: "t1", title: "Track One", subtitle: "Artist One", coverUrl: "/cover/1", streamUrl: "/stream/1" },
    { id: "t2", title: "Track Two", subtitle: "Artist Two", coverUrl: "/cover/2", streamUrl: "/stream/2" },
  ],
  groupTracks: [
    { id: "g1", title: "Album Track One", subtitle: "Artist", coverUrl: "/cover/g1", streamUrl: "/stream/g1" },
    { id: "g2", title: "Album Track Two", subtitle: "Artist", coverUrl: "/cover/g2", streamUrl: "/stream/g2" },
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

function track(id: string, libraryId = "music"): NowPlayingTrack {
  return { id, libraryId, title: id, subtitle: "", coverUrl: "", streamUrl: `/stream/${id}` };
}

// jsdom implements neither play() nor pause(); the provider calls both when playback state changes.
beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("now-playing badge", () => {
  it("the status hook is not re-rendered by timeupdate, only by track or play state", () => {
    let statusRenders = 0;
    let player!: ReturnType<typeof usePlayer>;
    function StatusProbe() {
      usePlayerStatus();
      statusRenders += 1;
      return null;
    }
    function PlayerProbe() {
      player = usePlayer();
      return null;
    }
    const { container } = render(
      <PlayerProvider>
        <StatusProbe />
        <PlayerProbe />
      </PlayerProvider>,
    );
    act(() => player.play(track("a")));
    const afterPlay = statusRenders;
    const audio = container.querySelector("audio")!;
    for (let second = 1; second <= 8; second += 1) {
      act(() => {
        Object.defineProperty(audio, "currentTime", { configurable: true, value: second });
        audio.dispatchEvent(new Event("timeupdate"));
      });
    }
    expect(player.position).toBe(8);
    expect(statusRenders).toBe(afterPlay);

    act(() => player.togglePlay());
    expect(statusRenders).toBe(afterPlay + 1);
  });

  it("shows the badge only on the current track's row and toggles play/pause without opening the row", () => {
    const itemClick = vi.fn();
    let player!: ReturnType<typeof usePlayer>;

    function Probe() {
      player = usePlayer();
      return null;
    }

    function WiredList() {
      const status = usePlayerStatus();
      return (
        <MediaList
          items={["a", "b"].map((id) => ({
            id,
            title: `Item ${id}`,
            coverUrl: `/cover/${id}`,
            nowPlaying: nowPlayingStateFor(status, { id, libraryId: "music" }),
            onClick: () => itemClick(id),
          }))}
        />
      );
    }

    render(
      <PlayerProvider>
        <Probe />
        <WiredList />
      </PlayerProvider>,
    );

    // Nothing is playing yet: no badge anywhere.
    expect(screen.queryByRole("button", { name: /^Pause |^Play / })).toBeNull();

    act(() => player.play(track("a")));
    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(within(items[0]!).getByRole("button", { name: "Pause Item a" }).getAttribute("aria-pressed")).toBe("true");
    expect(within(items[1]!).queryByRole("button", { name: /^Pause |^Play / })).toBeNull();

    // Pausing the current track keeps the badge (now a play glyph) so the item stays findable.
    const badge = within(items[0]!).getByRole("button", { name: "Pause Item a" });
    fireEvent.click(badge);
    expect(itemClick).not.toHaveBeenCalled();
    expect(within(items[0]!).getByRole("button", { name: "Play Item a" }).getAttribute("aria-pressed")).toBe("false");

    // Clicking the row itself still opens the item.
    fireEvent.click(within(items[0]!).getByText("Item a"));
    expect(itemClick).toHaveBeenCalledWith("a");
  });

  it("keeps the badge on the paused current track when nothing else matches", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    function WiredList() {
      const status = usePlayerStatus();
      return (
        <MediaList
          items={[
            {
              id: "a",
              title: "Episode",
              coverUrl: "/cover/a",
              nowPlaying: nowPlayingStateFor(status, { id: "a", libraryId: "podcasts" }),
            },
          ]}
        />
      );
    }
    render(
      <PlayerProvider>
        <Probe />
        <WiredList />
      </PlayerProvider>,
    );
    act(() => player.play(track("a", "podcasts")));
    act(() => player.togglePlay());
    expect(screen.getByRole("button", { name: "Play Episode" }).getAttribute("aria-pressed")).toBe("false");
  });

  it("does not match a track with the same id in another library", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    function WiredList() {
      const status = usePlayerStatus();
      return (
        <MediaList
          items={[
            {
              id: "shared",
              title: "Other library",
              coverUrl: "/cover/x",
              nowPlaying: nowPlayingStateFor(status, { id: "shared", libraryId: "audiobooks" }),
            },
          ]}
        />
      );
    }
    render(
      <PlayerProvider>
        <Probe />
        <WiredList />
      </PlayerProvider>,
    );
    act(() => player.play(track("shared", "music")));
    expect(screen.queryByRole("button", { name: /^Pause |^Play / })).toBeNull();
  });

  it("MusicCard and BookCard render the badge and keep the card click separate", () => {
    const musicClick = vi.fn();
    const bookClick = vi.fn();
    const toggle = vi.fn();
    render(
      <>
        <MusicCard title="Track One" artist="Artist" coverUrl="/c" nowPlaying={{ isPlaying: true, onTogglePlay: toggle }} onClick={musicClick} />
        <MusicCard title="Idle Track" artist="Artist" coverUrl="/c" onClick={musicClick} />
        <BookCard title="Chapter One" author="Author" coverUrl="/c" nowPlaying={{ isPlaying: false, onTogglePlay: toggle }} onClick={bookClick} />
      </>,
    );
    const pause = screen.getByRole("button", { name: "Pause Track One" });
    fireEvent.click(pause);
    expect(toggle).toHaveBeenCalledTimes(1);
    expect(musicClick).not.toHaveBeenCalled();

    const play = screen.getByRole("button", { name: "Play Chapter One" });
    fireEvent.click(play);
    expect(toggle).toHaveBeenCalledTimes(2);
    expect(bookClick).not.toHaveBeenCalled();

    expect(screen.queryByRole("button", { name: "Play Idle Track" })).toBeNull();

    // MusicCard is a native <button> (keyboard activation is the browser's), so the badge is a sibling. BookCard
    // is div[role=button] and its own Enter/Space handler still works.
    const musicCard = screen.getByText("Track One").closest("button")!;
    expect(musicCard.tagName).toBe("BUTTON");
    fireEvent.click(musicCard);
    expect(musicClick).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(screen.getByText("Chapter One").closest('[role="button"]')!, { key: " " });
    expect(bookClick).toHaveBeenCalledTimes(1);
  });

  it("ContinueListening shows the badge on the playing episode and toggles it without resuming", () => {
    const onPlay = vi.fn();
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const episode: ContinueAudio = {
      id: "ep1",
      libraryId: "podcasts",
      kind: "podcasts",
      title: "Merlin: Call of the Wyllt",
      subtitle: "Myths and Legends",
      coverUrl: "/art/ep1",
      streamUrl: "/stream/ep1",
      fraction: 0.25,
      positionSeconds: 900,
      durationSeconds: 3600,
    };
    render(
      <PlayerProvider>
        <Probe />
        <ContinueListening items={[episode]} onPlay={onPlay} />
      </PlayerProvider>,
    );
    expect(screen.queryByRole("button", { name: /^Pause |^Play / })).toBeNull();

    act(() => player.play({ id: "ep1", libraryId: "podcasts", title: episode.title, subtitle: episode.subtitle, coverUrl: episode.coverUrl, streamUrl: "/stream/ep1" }));
    const badge = screen.getByRole("button", { name: "Pause Merlin: Call of the Wyllt" });
    fireEvent.click(badge);
    expect(onPlay).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Play Merlin: Call of the Wyllt" }).getAttribute("aria-pressed")).toBe("false");
  });

  it("MediaShelf wires the badge into grid and list audio shelves for the current track only", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }
    const shelf = (layout: "grid" | "list") => (
      <PlayerProvider>
        <Probe />
        <MediaShelf libraryId="music" kind="music" source="audio" card="music" q="" layout={layout} noun="tracks" />
      </PlayerProvider>
    );

    const grid = render(shelf("grid"));
    expect(screen.queryByRole("button", { name: /^(Pause|Play) / })).toBeNull();
    act(() => player.play(track("t2", "music")));
    expect(screen.getByRole("button", { name: "Pause Track Two" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^(Pause|Play) Track One$/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Pause Track Two" }));
    // If the badge click leaked to the card, the shelf would call playQueue and flip isPlaying back to true.
    expect(player.isPlaying).toBe(false);
    expect(player.track?.id).toBe("t2");
    expect(screen.getByRole("button", { name: "Play Track Two" }).getAttribute("aria-pressed")).toBe("false");
    // The card itself still plays its item.
    fireEvent.click(screen.getByText("Track Two"));
    expect(player.isPlaying).toBe(true);
    grid.unmount();

    render(shelf("list"));
    act(() => player.play(track("t1", "music")));
    const rows = screen.getAllByRole("listitem");
    expect(within(rows[0]!).getByRole("button", { name: "Pause Track One" })).toBeTruthy();
    expect(within(rows[1]!).queryByRole("button", { name: /^(Pause|Play) / })).toBeNull();
  });

  it("AudioGroupTracks wires the badge into the music grid and the book-card list", () => {
    let player!: ReturnType<typeof usePlayer>;
    function Probe() {
      player = usePlayer();
      return null;
    }

    const musicGrid = render(
      <PlayerProvider>
        <Probe />
        <AudioGroupTracks libraryId="music" kind="music" groupType="albums" groupId="a1" layout="grid" onBack={() => {}} groupName="Album" />
      </PlayerProvider>,
    );
    act(() => player.play(track("g2", "music")));
    expect(screen.getByRole("button", { name: "Pause Album Track Two" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^(Pause|Play) Album Track One$/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Pause Album Track Two" }));
    expect(player.isPlaying).toBe(false);
    expect(player.track?.id).toBe("g2");
    musicGrid.unmount();

    render(
      <PlayerProvider>
        <Probe />
        <AudioGroupTracks libraryId="audiobooks" kind="audiobooks" groupType="series" groupId="s1" layout="list" onBack={() => {}} groupName="Series" />
      </PlayerProvider>,
    );
    act(() => player.play(track("g1", "audiobooks")));
    expect(screen.getByRole("button", { name: "Pause Album Track One" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^(Pause|Play) Album Track Two$/ })).toBeNull();
  });
});
