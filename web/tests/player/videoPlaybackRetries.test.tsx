import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The real hls.js is a 110 kB browser bundle loaded through a script tag; the component only uses these four members.
const hls = vi.hoisted(() => {
  const handlers: Record<string, ((event: string, data: unknown) => void)[]> = {};
  const loadSource = vi.fn();
  const destroy = vi.fn();
  const attachMedia = vi.fn();
  class FakeHls {
    static isSupported() {
      return true;
    }
    static Events = {
      MEDIA_ATTACHED: "mediaAttached",
      MANIFEST_PARSED: "manifestParsed",
      FRAG_LOADED: "fragLoaded",
      ERROR: "error",
    };
    attachMedia = attachMedia;
    loadSource = loadSource;
    destroy = destroy;
    on(event: string, listener: (event: string, data: unknown) => void) {
      (handlers[event] ??= []).push(listener);
    }
  }
  return { handlers, loadSource, destroy, FakeHls };
});

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.resolve(hls.FakeHls),
  nativeHlsSupport: () => false,
}));

vi.mock("../../src/features/library/api/videoProgress", () => ({
  fetchVideoProgress: () => Promise.resolve({ position_seconds: 0, duration_seconds: 6000, revision: 0 }),
  saveVideoProgress: () => Promise.resolve(),
  saveVideoSeek: () => Promise.resolve(),
}));

const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

function emit(event: string, data: unknown = {}) {
  for (const listener of hls.handlers[event] ?? []) listener(event, data);
}

const fatalNetworkError = { fatal: true, type: "networkError" };
/** Longer than the largest backoff in the allowance (500, 1000, 2000 ms). */
const PAST_BACKOFF_MS = 2500;

async function mountPlayer() {
  render(
    <VideoPlayback
      libraryId="films"
      itemId="a-film"
      title="A film"
      mediaRevision="r1"
      streamUrl={undefined}
      hlsUrl="/api/video-hls/films/a-film/index.m3u8"
      positionSeconds={0}
      durationSeconds={6000}
      audioTracks={[]}
      subtitleTracks={[]}
      onBack={() => {}}
      onOpenDetail={() => {}}
    />,
  );
  // The manifest attaches asynchronously (loadHls resolves, then MEDIA_ATTACHED fires).
  await act(async () => {});
  act(() => emit("mediaAttached"));
}

beforeEach(() => {
  vi.useFakeTimers();
  hls.handlers.error = [];
  hls.handlers.fragLoaded = [];
  hls.loadSource.mockClear();
});

afterEach(() => {
  cleanup();
  vi.clearAllTimers();
  vi.useRealTimers();
});

describe("VideoPlayback network recovery", () => {
  it("keeps retrying after four failures that each followed real playback", async () => {
    // The defect: three recovered blips spent a per-session allowance, so the fourth was terminal.
    await mountPlayer();
    const attached = hls.loadSource.mock.calls.length;
    for (let blip = 0; blip < 4; blip += 1) {
      act(() => emit("error", fatalNetworkError));
      act(() => void vi.advanceTimersByTime(PAST_BACKOFF_MS));
      act(() => emit("fragLoaded"));
    }
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(hls.loadSource.mock.calls.length - attached).toBe(4);
  });

  it("stops after three consecutive failures with nothing loaded in between", async () => {
    await mountPlayer();
    const attached = hls.loadSource.mock.calls.length;
    for (let attempt = 0; attempt < 4; attempt += 1) {
      act(() => emit("error", fatalNetworkError));
      act(() => void vi.advanceTimersByTime(PAST_BACKOFF_MS));
    }
    expect(screen.getByText("Playback stopped. Try again.")).toBeTruthy();
    expect(hls.loadSource.mock.calls.length - attached).toBe(3);
  });
});
