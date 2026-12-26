import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("../../src/features/library/api/videoProgress", () => ({
  fetchVideoProgress: vi.fn(() => Promise.resolve({ position_seconds: 0, duration_seconds: 6000, revision: 0 })),
  saveVideoProgress: vi.fn(() => Promise.resolve()),
  saveVideoSeek: vi.fn(() => Promise.resolve()),
}));

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

type FakeCue = { text: string };

class FakeTextTrack {
  id: string;
  mode: "disabled" | "hidden" | "showing" = "disabled";
  activeCues: FakeCue[] | null = [];
  private listeners = new Map<string, Set<() => void>>();
  constructor(id: string) {
    this.id = id;
  }
  addEventListener(type: string, listener: () => void) {
    let set = this.listeners.get(type);
    if (set === undefined) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(listener);
  }
  removeEventListener(type: string, listener: () => void) {
    this.listeners.get(type)?.delete(listener);
  }
  emit(type: string) {
    for (const listener of this.listeners.get(type) ?? []) listener();
  }
}

const trackLists = new WeakMap<HTMLMediaElement, FakeTextTrack[]>();
const originalTextTracks = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, "textTracks");

function tracksFor(video: HTMLMediaElement): FakeTextTrack[] {
  let list = trackLists.get(video);
  if (list === undefined) {
    list = [...video.querySelectorAll("track")].map(
      (element) => new FakeTextTrack(element.getAttribute("id") ?? ""),
    );
    trackLists.set(video, list);
  }
  return list;
}

function trackById(video: HTMLMediaElement, id: string): FakeTextTrack {
  const track = tracksFor(video).find((entry) => entry.id === id);
  if (track === undefined) throw new Error(`missing fake text track ${id}`);
  return track;
}

function trackElement(container: HTMLElement, id: string): HTMLTrackElement {
  const element = container.querySelector<HTMLTrackElement>(`track[id="${id}"]`);
  if (element === null) throw new Error(`missing track element ${id}`);
  return element;
}

function setCues(track: FakeTextTrack, lines: string[]) {
  track.activeCues = lines.map((text) => ({ text }));
}

const subtitleTracks = [
  { index: 3, language: "spa", text: true },
  { index: 4, title: "Signs", text: true },
];

function renderPlayer(props: Partial<React.ComponentProps<typeof VideoPlayback>> = {}) {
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
      subtitleTracks={subtitleTracks}
      onBack={() => {}}
      onOpenDetail={() => {}}
      {...props}
    />,
  );
}

beforeEach(() => {
  Object.defineProperty(HTMLMediaElement.prototype, "textTracks", {
    configurable: true,
    get(this: HTMLMediaElement) {
      return tracksFor(this);
    },
  });
});

afterEach(() => {
  cleanup();
  if (originalTextTracks === undefined) delete (HTMLMediaElement.prototype as { textTracks?: unknown }).textTracks;
  else Object.defineProperty(HTMLMediaElement.prototype, "textTracks", originalTextTracks);
});

describe("VideoPlayback native fullscreen and picture-in-picture subtitles", () => {
  it("shows the chosen text track in native fullscreen, hides the overlay, and reverses on exit", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3 });
    const video = container.querySelector("video")!;
    const track3 = trackById(video, "3");
    const track4 = trackById(video, "4");
    expect(track3.mode).toBe("hidden");
    expect(track4.mode).toBe("disabled");

    setCues(track3, ["Hello there"]);
    act(() => {
      track3.emit("cuechange");
    });
    expect(screen.getByText("Hello there")).toBeTruthy();

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(track3.mode).toBe("showing");
    expect(track4.mode).toBe("disabled");
    expect(screen.queryByText("Hello there")).toBeNull();

    act(() => {
      video.dispatchEvent(new Event("canplay"));
    });
    expect(track3.mode).toBe("showing");
    expect(screen.queryByText("Hello there")).toBeNull();

    act(() => {
      video.dispatchEvent(new Event("webkitendfullscreen"));
    });
    expect(track3.mode).toBe("hidden");
    expect(track4.mode).toBe("disabled");
    expect(screen.getByText("Hello there")).toBeTruthy();
  });

  it("keeps the native mode through a track switch and stream recovery", async () => {
    const onSubtitleTrackChange = vi.fn();
    const { container } = renderPlayer({ initialSubtitleIndex: 3, onSubtitleTrackChange });
    const video = container.querySelector("video")!;
    const track3 = trackById(video, "3");
    const track4 = trackById(video, "4");

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(track3.mode).toBe("showing");

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Signs" }));
    expect(onSubtitleTrackChange).toHaveBeenCalledWith(4);
    expect(track3.mode).toBe("disabled");
    expect(track4.mode).toBe("showing");

    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("loadeddata"));
      video.dispatchEvent(new Event("canplay"));
    });
    expect(track4.mode).toBe("showing");
    expect(track3.mode).toBe("disabled");
    expect(container.querySelector("video")).toBe(video);
  });

  it("adopts a subtitle or Off chosen in the native player menu on return", async () => {
    const onSubtitleTrackChange = vi.fn();
    const { container } = renderPlayer({ initialSubtitleIndex: 3, onSubtitleTrackChange });
    const video = container.querySelector("video")!;
    const track3 = trackById(video, "3");
    const track4 = trackById(video, "4");

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(track3.mode).toBe("showing");

    // Native menu: someone switches to track 4.
    track3.mode = "disabled";
    track4.mode = "showing";
    act(() => {
      video.dispatchEvent(new Event("webkitendfullscreen"));
    });
    expect(onSubtitleTrackChange).toHaveBeenLastCalledWith(4);
    expect(track4.mode).toBe("hidden");
    expect(track3.mode).toBe("disabled");

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(track4.mode).toBe("showing");

    // Native menu: someone turns subtitles Off.
    track4.mode = "disabled";
    act(() => {
      video.dispatchEvent(new Event("webkitendfullscreen"));
    });
    expect(onSubtitleTrackChange).toHaveBeenLastCalledWith(undefined);
    expect(track4.mode).toBe("disabled");
    expect(track3.mode).toBe("disabled");
  });

  it("uses showing in picture-in-picture and returns to hidden and the overlay on leave", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3 });
    const video = container.querySelector("video")!;
    const track3 = trackById(video, "3");
    setCues(track3, ["PiP line"]);
    act(() => {
      track3.emit("cuechange");
    });
    expect(screen.getByText("PiP line")).toBeTruthy();

    Object.defineProperty(document, "pictureInPictureElement", { configurable: true, value: video });
    act(() => {
      video.dispatchEvent(new Event("enterpictureinpicture"));
    });
    expect(track3.mode).toBe("showing");
    expect(screen.queryByText("PiP line")).toBeNull();

    Object.defineProperty(document, "pictureInPictureElement", { configurable: true, value: null });
    act(() => {
      video.dispatchEvent(new Event("leavepictureinpicture"));
    });
    expect(track3.mode).toBe("hidden");
    expect(screen.getByText("PiP line")).toBeTruthy();
    delete (document as { pictureInPictureElement?: unknown }).pictureInPictureElement;
  });
});

describe("VideoPlayback subtitle loading, errors and late cues", () => {
  it("shows Loading subtitles, draws a late-arriving cue at the current time, and hides the loading line", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3 });
    const video = container.querySelector("video")!;
    Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: 42 });
    expect(screen.getByText("Loading subtitles")).toBeTruthy();

    const track3 = trackById(video, "3");
    setCues(track3, ["Late line"]);
    act(() => {
      trackElement(container, "3").dispatchEvent(new Event("load"));
    });
    expect(screen.queryByText("Loading subtitles")).toBeNull();
    expect(screen.getByText("Late line")).toBeTruthy();
  });

  it("shows a failure with a retry icon and reloads the chosen track on retry", async () => {
    const { container } = renderPlayer({ initialSubtitleIndex: 3 });
    const video = container.querySelector("video")!;

    act(() => {
      trackElement(container, "3").dispatchEvent(new Event("error"));
    });
    expect(screen.getByText("Subtitles could not be loaded")).toBeTruthy();
    expect(screen.getByRole("button", { name: /retry/i })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /retry/i }));
    expect(screen.getByText("Loading subtitles")).toBeTruthy();
    expect(trackElement(container, "3").getAttribute("src")).toContain("retry=1");

    const track3 = trackById(video, "3");
    setCues(track3, ["After retry"]);
    act(() => {
      trackElement(container, "3").dispatchEvent(new Event("load"));
    });
    expect(screen.queryByText("Subtitles could not be loaded")).toBeNull();
    expect(screen.getByText("After retry")).toBeTruthy();
  });

  it("still draws ordinary captions after a track switch and clears them when turned off", async () => {
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    expect(screen.queryByText("Loading subtitles")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "SPA" }));
    expect(trackById(video, "3").mode).toBe("hidden");
    expect(screen.getByText("Loading subtitles")).toBeTruthy();

    act(() => {
      trackElement(container, "3").dispatchEvent(new Event("load"));
    });
    setCues(trackById(video, "3"), ["Normal caption"]);
    act(() => {
      trackById(video, "3").emit("cuechange");
    });
    expect(screen.getByText("Normal caption")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    expect(trackById(video, "3").mode).toBe("disabled");
    expect(screen.queryByText("Normal caption")).toBeNull();
  });
});
