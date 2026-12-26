import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";

const hls = vi.hoisted(() => {
  const sources: string[] = [];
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
    on(event: string, listener: (event: string, data: unknown) => void) {
      (this.handlers[event] ??= []).push(listener);
      if (event === "mediaAttached" && this.attached) listener(event, {});
    }
  }
  return { sources, FakeHls };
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

const { VideoDetailScreen } = await import("../../src/features/library/screens/VideoDetailScreen");
const { VideoPlayerScreen } = await import("../../src/features/library/screens/VideoPlayerScreen");
const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

const multiTrackItem = {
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
};

function stubFetch(item: Record<string, unknown>) {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/videos" && url.searchParams.get("library") === "films") {
        return Promise.resolve(json([item], { "X-Total-Count": "1" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    }),
  );
}

/** Detail → play flow with a stub player, so the full navigation search (including restart=1) stays inspectable. */
async function renderDetailWithStubPlayer(item: Record<string, unknown>) {
  stubFetch(item);
  const root = createRootRoute({ component: () => <Outlet /> });
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: VideoDetailScreen,
  });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    component: () => <div>player stub</div>,
  });
  const router = createRouter({
    routeTree: root.addChildren([detail, play]),
    history: createMemoryHistory({ initialEntries: ["/library/video/films/movie-1"] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  expect(await screen.findByText("Overdrive")).toBeTruthy();
  return { router };
}

/** Real player screen mounted directly at a play URL. */
async function renderPlayerRoute(item: Record<string, unknown>, entry: string) {
  stubFetch(item);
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

beforeEach(() => {
  hls.sources.length = 0;
  progressApi.fetchVideoProgress.mockReset();
  progressApi.saveVideoProgress.mockReset();
  progressApi.saveVideoSeek.mockReset();
  progressApi.fetchVideoProgress.mockResolvedValue({ position_seconds: 0, duration_seconds: 6000, revision: 0 });
  progressApi.saveVideoProgress.mockResolvedValue(undefined);
  progressApi.saveVideoSeek.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("VideoDetailScreen pre-play track selectors", () => {
  it("hides both selectors for a single-audio item with no subtitles", async () => {
    await renderDetailWithStubPlayer({
      ...multiTrackItem,
      audio_streams: [{ index: 1, default: true }],
      subtitle_streams: [],
    });
    expect(screen.queryByRole("button", { name: "Audio" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Subtitles" })).toBeNull();
  });

  it("offers the audio selector only when there is more than one audio stream", async () => {
    await renderDetailWithStubPlayer({
      ...multiTrackItem,
      audio_streams: [
        { index: 1, title: "English 5.1", default: true },
        { index: 2, language: "jpn" },
      ],
      subtitle_streams: [],
    });
    expect(screen.getByRole("button", { name: "Audio" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Subtitles" })).toBeNull();
  });

  it("labels audio (title → language → Track N) and subtitles like the player's menu", async () => {
    await renderDetailWithStubPlayer({
      ...multiTrackItem,
      audio_streams: [
        { index: 1, title: "English 5.1", default: true },
        { index: 2, language: "jpn" },
        { index: 5 },
      ],
      subtitle_streams: [
        { index: 3, language: "spa", text: true },
        { index: 4, title: "Signs", text: true },
        { index: 6, title: "PGS", text: false },
      ],
    });
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("English 5.1");
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    expect(screen.getByRole("menuitemradio", { name: "English 5.1" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("menuitemradio", { name: "JPN" })).toBeTruthy();
    expect(screen.getByRole("menuitemradio", { name: "Track 5" })).toBeTruthy();

    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("Off");
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("menuitemradio", { name: "SPA" })).toBeTruthy();
    expect(screen.getByRole("menuitemradio", { name: "Signs" })).toBeTruthy();
    expect(screen.getByRole("menuitemradio", { name: "PGS (image)" })).toBeTruthy();
  });

  it("opens the player with audio=2 and subtitle=3 after choosing them and pressing Play", async () => {
    const { router } = await renderDetailWithStubPlayer(multiTrackItem);
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "JPN" }));
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "SPA" }));
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("JPN");
    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("SPA");

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({ audio: "2", subtitle: "3" });
  });

  it("omits audio/subtitle params when the defaults are kept", async () => {
    const { router } = await renderDetailWithStubPlayer(multiTrackItem);
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toEqual({});
  });

  it("carries audio and subtitle through From the start alongside restart=1 and the chosen source", async () => {
    const { router } = await renderDetailWithStubPlayer({
      ...multiTrackItem,
      progress: { position_seconds: 1200, duration_seconds: 6000 },
      versions: [
        { id: "src-qhd", label: "QHD" },
        { id: "src-1080", label: "1080p WEB-DL" },
      ],
    });
    fireEvent.click(screen.getByRole("button", { name: "Version" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "1080p WEB-DL" }));
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "JPN" }));
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "SPA" }));
    fireEvent.click(screen.getByRole("button", { name: "Start from the beginning" }));

    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({
      restart: "1",
      source: "src-1080",
      audio: "2",
      subtitle: "3",
    });
  });

  it("keeps an untouched From the start navigation to restart and source only", async () => {
    const { router } = await renderDetailWithStubPlayer({
      ...multiTrackItem,
      progress: { position_seconds: 1200, duration_seconds: 6000 },
      versions: [
        { id: "src-qhd", label: "QHD" },
        { id: "src-1080", label: "1080p WEB-DL" },
      ],
    });
    fireEvent.click(screen.getByRole("button", { name: "Start from the beginning" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({ restart: "1", source: "src-qhd" });
    expect(router.state.location.search).not.toHaveProperty("audio");
    expect(router.state.location.search).not.toHaveProperty("subtitle");
  });

  it("hides the audio selector for a DirectPlay item (stream_url set) and omits audio from Play and From the start", async () => {
    const directPlay = {
      ...multiTrackItem,
      stream_url: "/videos/films/movie-1/stream",
      hls_url: undefined,
      progress: { position_seconds: 1200, duration_seconds: 6000 },
    };
    const { router } = await renderDetailWithStubPlayer(directPlay);
    expect(screen.queryByRole("button", { name: "Audio" })).toBeNull();
    // Subtitles still work on DirectPlay: the player renders <track> regardless of stream_url.
    expect(screen.getByRole("button", { name: "Subtitles" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "SPA" }));

    fireEvent.click(screen.getByRole("button", { name: "Resume at 20:00" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({ subtitle: "3" });
    expect(router.state.location.search).not.toHaveProperty("audio");

    cleanup();
    const second = await renderDetailWithStubPlayer(directPlay);
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "SPA" }));
    fireEvent.click(screen.getByRole("button", { name: "Start from the beginning" }));
    await waitFor(() => expect(second.router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(second.router.state.location.search).toMatchObject({ restart: "1", subtitle: "3" });
    expect(second.router.state.location.search).not.toHaveProperty("audio");
  });

  it("offers the audio selector for a direct-playable item with hls_url and carries the pick to Play", async () => {
    const { router } = await renderDetailWithStubPlayer({
      ...multiTrackItem,
      stream_url: "/api/jellyfin-stream/films/movie-1?source=src-1",
      hls_url: "/api/jellyfin-hls/films/movie-1/1/index.m3u8?source=src-1",
    });
    expect(screen.getByRole("button", { name: "Audio" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "JPN" }));
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("JPN");
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({ audio: "2" });
  });
});

describe("VideoPlayerScreen initial tracks from the route", () => {
  it("starts on the chosen audio playlist and subtitle track", async () => {
    const { container } = await renderPlayerRoute(
      multiTrackItem,
      "/play/films/movie-1?audio=2&subtitle=3",
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    const track = container.querySelector('track[id="3"]');
    expect(track?.getAttribute("src")).toBe("/api/video-subtitles/films/movie-1/3.vtt");

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "SPA" }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("false");
  });

  it("falls back to the default audio and subtitles off when params are absent", async () => {
    await renderPlayerRoute(multiTrackItem, "/play/films/movie-1");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");
  });

  it("ignores malformed or unknown audio/subtitle params and keeps the defaults", async () => {
    await renderPlayerRoute(multiTrackItem, "/play/films/movie-1?audio=99&subtitle=abc");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");

    cleanup();
    hls.sources.length = 0;
    await renderPlayerRoute(multiTrackItem, "/play/films/movie-1?audio=-1&subtitle=99");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");
  });

  it("keeps the in-player audio menu working after starting on a chosen track", async () => {
    await renderPlayerRoute(multiTrackItem, "/play/films/movie-1?audio=2");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    expect(screen.getByRole("menuitemradio", { name: "JPN" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("menuitemradio", { name: "English 5.1" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
  });
});

describe("VideoPlayback initialAudioIndex/initialSubtitleIndex", () => {
  function renderPlayer(props: Partial<React.ComponentProps<typeof VideoPlayback>> = {}) {
    return render(
      <VideoPlayback
        libraryId="films"
        itemId="movie-1"
        title="Overdrive"
        mediaRevision="rev-1"
        streamUrl={undefined}
        hlsUrl="/api/video-hls/films/movie-1/1/index.m3u8"
        positionSeconds={0}
        durationSeconds={6000}
        audioTracks={multiTrackItem.audio_streams}
        subtitleTracks={multiTrackItem.subtitle_streams}
        onBack={() => {}}
        onOpenDetail={() => {}}
        {...props}
      />,
    );
  }

  it("uses a matching initial audio index and subtitle index", async () => {
    const { container } = renderPlayer({ initialAudioIndex: 2, initialSubtitleIndex: 4 });
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    expect(container.querySelector('track[id="4"]')?.getAttribute("src")).toBe(
      "/api/video-subtitles/films/movie-1/4.vtt",
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Signs" }).getAttribute("aria-checked")).toBe("true");
  });

  it("falls back to default audio and subtitles off for non-matching indexes", async () => {
    renderPlayer({ initialAudioIndex: 7, initialSubtitleIndex: 8 });
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");
  });

  it("starts with audio and subtitle but still exposes the existing in-player menus", async () => {
    renderPlayer({ initialAudioIndex: 2 });
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    expect(screen.getByRole("button", { name: "Audio track" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Subtitles" })).toBeTruthy();
  });
});
