import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";

const hls = vi.hoisted(() => {
  const sources: string[] = [];
  const instances: { emit: (event: string, data?: unknown) => void }[] = [];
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
    private attached = false;
    private handlers: Record<string, ((event: string, data: unknown) => void)[]> = {};
    attachMedia = vi.fn(() => {
      this.attached = true;
    });
    loadSource = vi.fn((url: string) => {
      sources.push(url);
    });
    destroy = vi.fn();
    emit = (event: string, data: unknown = {}) => {
      for (const listener of this.handlers[event] ?? []) listener(event, data);
    };
    on(event: string, listener: (event: string, data: unknown) => void) {
      (this.handlers[event] ??= []).push(listener);
      if (event === "mediaAttached" && this.attached) listener(event, {});
    }
    constructor() {
      instances.push(this);
    }
  }
  return { sources, instances, FakeHls };
});

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.resolve(hls.FakeHls),
  nativeHlsSupport: () => false,
}));

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoPlayerScreen } = await import("../../src/features/library/screens/VideoPlayerScreen");

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

const item = {
  id: "movie-1",
  title: "Overdrive",
  revision: "rev-1",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  audio_streams: [
    { index: 1, language: "eng", title: "English 5.1", default: true },
    { index: 2, language: "jpn" },
  ],
  subtitle_streams: [
    { index: 3, language: "spa", text: true },
    { index: 4, title: "Signs", text: true },
  ],
  versions: [
    { id: "src-a", label: "Version A" },
    { id: "src-b", label: "Version B" },
  ],
};

function stubItemFetch(itemData: Record<string, unknown>) {
  return vi.fn((input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === "films") {
      return Promise.resolve(json([itemData], { "X-Total-Count": "1" }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  });
}

async function renderPlayerRoute(itemData: Record<string, unknown>, entry: string) {
  vi.stubGlobal("fetch", stubItemFetch(itemData));
  const root = createRootRoute({ component: () => <Outlet /> });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    validateSearch: (search: Record<string, unknown>) =>
      search as { restart?: string; source?: string; audio?: string; subtitle?: string },
    component: VideoPlayerScreen,
  });
  const router = createRouter({
    routeTree: root.addChildren([play]),
    history: createMemoryHistory({ initialEntries: [entry] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  await screen.findByText("Overdrive");
  return { ...view, router };
}

function stubPlaying(video: HTMLVideoElement) {
  Object.defineProperty(video, "paused", { configurable: true, get: () => false });
  const play = vi.fn().mockResolvedValue(undefined);
  video.play = play as unknown as HTMLVideoElement["play"];
  return play;
}

beforeEach(() => {
  hls.sources.length = 0;
  hls.instances.length = 0;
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
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("VideoPlayerScreen failed load", () => {
  it("offers Retry and Back instead of a dead-end line of text", async () => {
    const fetchSpy = vi.fn().mockResolvedValue(new Response("boom", { status: 500 }));
    vi.stubGlobal("fetch", fetchSpy);
    const root = createRootRoute({ component: () => <Outlet /> });
    const previous = createRoute({
      getParentRoute: () => root,
      path: "/library",
      component: () => <div>Previous screen</div>,
    });
    const play = createRoute({
      getParentRoute: () => root,
      path: "/play/$libraryId/$itemId",
      validateSearch: (search: Record<string, unknown>) =>
        search as { restart?: string; source?: string; audio?: string; subtitle?: string },
      component: VideoPlayerScreen,
    });
    const router = createRouter({
      routeTree: root.addChildren([previous, play]),
      history: createMemoryHistory({
        initialEntries: ["/library", "/play/films/movie-1"],
        initialIndex: 1,
      }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("This video could not be loaded.")).toBeTruthy();
    const before = fetchSpy.mock.calls.length;
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(fetchSpy.mock.calls.length).toBeGreaterThan(before));

    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/library"));
    expect(await screen.findByText("Previous screen")).toBeTruthy();
  });
});

describe("VideoPlayerScreen URL sync", () => {
  it("replaces the audio param in the URL without adding history or restarting playback", async () => {
    const { container, router } = await renderPlayerRoute(item, "/play/films/movie-1");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    const historyLength = router.history.length;
    const video = container.querySelector("video")!;
    const play = stubPlaying(video);

    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "JPN" }));

    await waitFor(() => expect(router.state.location.search).toMatchObject({ audio: "2" }));
    expect(router.history.length).toBe(historyLength);
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    expect(container.querySelector("video")).toBe(video);

    act(() => hls.instances.at(-1)!.emit("manifestParsed"));
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
  });

  it("replaces the subtitle param and records the explicit off when subtitles turn off", async () => {
    const { container, router } = await renderPlayerRoute(item, "/play/films/movie-1");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    const historyLength = router.history.length;
    const video = container.querySelector("video")!;

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Signs" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ subtitle: "4" }));
    expect(router.history.length).toBe(historyLength);
    expect(container.querySelector("video")).toBe(video);

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ subtitle: "off" }));
    expect(router.history.length).toBe(historyLength);
  });

  it("replaces the version source param and keeps playing", async () => {
    const { container, router } = await renderPlayerRoute(
      item,
      "/play/films/movie-1?source=src-a",
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-a"),
    );
    const historyLength = router.history.length;
    const video = container.querySelector("video")!;
    const play = stubPlaying(video);

    fireEvent.click(screen.getByRole("button", { name: "Version" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));

    await waitFor(() => expect(router.state.location.search).toMatchObject({ source: "src-b" }));
    expect(router.history.length).toBe(historyLength);
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-b"),
    );
    expect(container.querySelector("video")).toBe(video);

    act(() => hls.instances.at(-1)!.emit("manifestParsed"));
    await act(async () => {});
    expect(play).toHaveBeenCalledTimes(1);
  });
});
