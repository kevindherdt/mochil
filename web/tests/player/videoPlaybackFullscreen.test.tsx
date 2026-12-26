import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("../../src/features/library/api/videoProgress", () => ({
  fetchVideoProgress: vi.fn(() =>
    Promise.resolve({ position_seconds: 0, duration_seconds: 6000, revision: 0 }),
  ),
  saveVideoProgress: vi.fn(() => Promise.resolve()),
  saveVideoSeek: vi.fn(() => Promise.resolve()),
}));

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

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

const originalFullscreenEnabled = Object.getOwnPropertyDescriptor(document, "fullscreenEnabled");
const originalFullscreenElement = Object.getOwnPropertyDescriptor(document, "fullscreenElement");

function setDocumentFullscreen(enabled: boolean, element: Element | null = null) {
  Object.defineProperty(document, "fullscreenEnabled", { configurable: true, value: enabled });
  Object.defineProperty(document, "fullscreenElement", { configurable: true, value: element });
}

function stubWebKitEnter(video: HTMLVideoElement) {
  const enter = vi.fn();
  Object.defineProperty(video, "webkitEnterFullscreen", { configurable: true, value: enter });
  return enter;
}

beforeEach(() => {
  setDocumentFullscreen(false, null);
});

afterEach(() => {
  cleanup();
  if (originalFullscreenEnabled === undefined) delete (document as { fullscreenEnabled?: unknown }).fullscreenEnabled;
  else Object.defineProperty(document, "fullscreenEnabled", originalFullscreenEnabled);
  if (originalFullscreenElement === undefined) delete (document as { fullscreenElement?: unknown }).fullscreenElement;
  else Object.defineProperty(document, "fullscreenElement", originalFullscreenElement);
});

describe("VideoPlayback fullscreen fallback", () => {
  it("uses the video WebKit fullscreen on iOS and tracks its begin/end events", async () => {
    setDocumentFullscreen(false, null);
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    const enter = stubWebKitEnter(video);
    const button = screen.getByRole("button", { name: "Fullscreen" });
    expect(button.getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(button);
    await waitFor(() => expect(enter).toHaveBeenCalledTimes(1));
    expect(button.getAttribute("aria-pressed")).toBe("false");

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(button.getAttribute("aria-pressed")).toBe("true");

    act(() => {
      video.dispatchEvent(new Event("webkitendfullscreen"));
    });
    expect(button.getAttribute("aria-pressed")).toBe("false");
  });

  it("uses Element fullscreen when available and never calls the WebKit method", async () => {
    setDocumentFullscreen(true, null);
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    const shell = video.parentElement!;
    const requestFullscreen = vi.fn(() => Promise.resolve());
    Object.defineProperty(shell, "requestFullscreen", { configurable: true, value: requestFullscreen });
    const enter = stubWebKitEnter(video);

    fireEvent.click(screen.getByRole("button", { name: "Fullscreen" }));
    await waitFor(() => expect(requestFullscreen).toHaveBeenCalledTimes(1));
    expect(enter).not.toHaveBeenCalled();
  });

  it("falls back to WebKit fullscreen when Element fullscreen rejects", async () => {
    setDocumentFullscreen(true, null);
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    const shell = video.parentElement!;
    const requestFullscreen = vi.fn(() => Promise.reject(new Error("fullscreen refused")));
    Object.defineProperty(shell, "requestFullscreen", { configurable: true, value: requestFullscreen });
    const enter = stubWebKitEnter(video);

    fireEvent.click(screen.getByRole("button", { name: "Fullscreen" }));
    await waitFor(() => expect(requestFullscreen).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(enter).toHaveBeenCalledTimes(1));
  });

  it("falls back to WebKit when the unprefixed Fullscreen API is absent (the iPhone shape)", async () => {
    // Real iOS Safari/PWA: fullscreenEnabled, fullscreenElement and exitFullscreen are all undefined.
    delete (document as { fullscreenEnabled?: unknown }).fullscreenEnabled;
    delete (document as { fullscreenElement?: unknown }).fullscreenElement;
    delete (document as { exitFullscreen?: unknown }).exitFullscreen;
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    const shell = video.parentElement!;
    Object.defineProperty(shell, "requestFullscreen", { configurable: true, value: undefined });
    const enter = stubWebKitEnter(video);
    const button = screen.getByRole("button", { name: "Fullscreen" });

    fireEvent.click(button);
    await waitFor(() => expect(enter).toHaveBeenCalledTimes(1));
    expect(button.getAttribute("aria-pressed")).toBe("false");

    act(() => {
      video.dispatchEvent(new Event("webkitbeginfullscreen"));
    });
    expect(button.getAttribute("aria-pressed")).toBe("true");
    act(() => {
      video.dispatchEvent(new Event("webkitendfullscreen"));
    });
    expect(button.getAttribute("aria-pressed")).toBe("false");
  });

  it("does nothing and does not throw when no fullscreen API exists", async () => {
    setDocumentFullscreen(false, null);
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    const shell = video.parentElement!;
    Object.defineProperty(shell, "requestFullscreen", { configurable: true, value: undefined });
    Object.defineProperty(video, "webkitEnterFullscreen", { configurable: true, value: undefined });
    Object.defineProperty(video, "webkitRequestFullScreen", { configurable: true, value: undefined });

    const button = screen.getByRole("button", { name: "Fullscreen" });
    expect(() => fireEvent.click(button)).not.toThrow();
    await act(async () => {});
    expect(button.getAttribute("aria-pressed")).toBe("false");
    expect(document.fullscreenElement).toBeNull();
  });
});

describe("VideoPlayback orientation lock", () => {
  const originalOrientation = Object.getOwnPropertyDescriptor(window.screen, "orientation");

  afterEach(() => {
    if (originalOrientation === undefined) delete (window.screen as { orientation?: unknown }).orientation;
    else Object.defineProperty(window.screen, "orientation", originalOrientation);
  });

  it("does not lock orientation on an ordinary tap before fullscreen", async () => {
    const lock = vi.fn(() => Promise.resolve());
    const unlock = vi.fn();
    Object.defineProperty(window.screen, "orientation", {
      configurable: true,
      value: { lock, unlock },
    });
    renderPlayer();
    act(() => {
      window.dispatchEvent(new Event("pointerup"));
    });
    await act(async () => {});
    expect(lock).not.toHaveBeenCalled();
  });

  it("locks on entering fullscreen and releases when leaving fullscreen", async () => {
    const lock = vi.fn(() => Promise.resolve());
    const unlock = vi.fn();
    Object.defineProperty(window.screen, "orientation", {
      configurable: true,
      value: { lock, unlock },
    });
    setDocumentFullscreen(true, null);
    const { container } = renderPlayer();
    const video = container.querySelector("video")!;
    const shell = video.parentElement!;
    let active: Element | null = null;
    Object.defineProperty(document, "fullscreenElement", { configurable: true, get: () => active });
    const requestFullscreen = vi.fn(() => {
      active = shell;
      document.dispatchEvent(new Event("fullscreenchange"));
      return Promise.resolve();
    });
    const exitFullscreen = vi.fn(() => {
      active = null;
      document.dispatchEvent(new Event("fullscreenchange"));
      return Promise.resolve();
    });
    Object.defineProperty(shell, "requestFullscreen", { configurable: true, value: requestFullscreen });
    Object.defineProperty(document, "exitFullscreen", { configurable: true, value: exitFullscreen });

    const button = screen.getByRole("button", { name: "Fullscreen" });
    fireEvent.click(button);
    await waitFor(() => expect(lock).toHaveBeenCalledWith("landscape"));
    expect(unlock).not.toHaveBeenCalled();

    fireEvent.click(button);
    await waitFor(() => expect(unlock).toHaveBeenCalled());
    expect(active).toBeNull();
  });

  it("releases a held orientation lock when the player unmounts", async () => {
    const lock = vi.fn(() => Promise.resolve());
    const unlock = vi.fn();
    Object.defineProperty(window.screen, "orientation", {
      configurable: true,
      value: { lock, unlock },
    });
    setDocumentFullscreen(true, null);
    const { container, unmount } = renderPlayer();
    const video = container.querySelector("video")!;
    const shell = video.parentElement!;
    Object.defineProperty(shell, "requestFullscreen", {
      configurable: true,
      value: vi.fn(() => Promise.resolve()),
    });
    fireEvent.click(screen.getByRole("button", { name: "Fullscreen" }));
    await waitFor(() => expect(lock).toHaveBeenCalledWith("landscape"));
    unmount();
    expect(unlock).toHaveBeenCalled();
  });
});
