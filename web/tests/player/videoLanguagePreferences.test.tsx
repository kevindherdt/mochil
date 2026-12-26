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
  const instances: FakeHls[] = [];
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

const { VideoDetailScreen } = await import("../../src/features/library/screens/VideoDetailScreen");
const { VideoPlayerScreen } = await import("../../src/features/library/screens/VideoPlayerScreen");
const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

interface FetchCall {
  url: URL;
  method: string;
  body?: unknown;
  status?: number;
}

function installFetch(
  items: (source: string | null) => Record<string, unknown>,
  options: { preferenceStatus?: () => number } = {},
) {
  const calls: FetchCall[] = [];
  const subtitleRequests: URL[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = new URL(String(input), "http://localhost");
    const method = init.method ?? "GET";
    const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
    calls.push({ url, method, body });
    if (url.pathname === "/api/videos") {
      return json([items(url.searchParams.get("source"))], { "X-Total-Count": "1" });
    }
    if (url.pathname === "/api/video-preferences") {
      const status = options.preferenceStatus?.() ?? 200;
      if (status >= 400) return new Response("failed", { status });
      return json({ defaults: {}, shows: [] });
    }
    if (url.pathname.startsWith("/api/video-subtitles/")) {
      subtitleRequests.push(url);
      return new Response("WEBVTT\n", { status: 200, headers: { "Content-Type": "text/vtt" } });
    }
    return new Response("not found", { status: 404 });
  });
  vi.stubGlobal("fetch", fetchMock);
  return { calls, subtitleRequests, fetchMock };
}

const languageTracks = {
  id: "movie-1",
  title: "Overdrive",
  revision: "rev-1",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  preference_key: "film:movie-1",
  audio_streams: [
    { index: 1, language: "eng", title: "English 5.1", default: true },
    { index: 2, language: "jpn", title: "Japanese", default: false },
  ],
  subtitle_streams: [
    { index: 3, language: "spa", title: "Spanish", text: true },
    { index: 4, language: "eng", title: "English", text: true },
  ],
};

function preferenceCalls(calls: FetchCall[]) {
  return calls.filter((call) => call.url.pathname === "/api/video-preferences" && call.method === "PUT");
}

function stubMedia(video: HTMLVideoElement) {
  let time = 0;
  let paused = true;
  Object.defineProperty(video, "currentTime", {
    configurable: true,
    get: () => time,
    set: (value: number) => {
      time = value;
    },
  });
  Object.defineProperty(video, "paused", { configurable: true, get: () => paused });
  const play = vi.fn(() => Promise.resolve());
  video.play = play as unknown as HTMLVideoElement["play"];
  return {
    getTime: () => time,
    setTime: (value: number) => {
      time = value;
    },
    setPaused: (value: boolean) => {
      paused = value;
    },
    play,
  };
}

async function renderDetail(item: Record<string, unknown>) {
  const fetch = installFetch(() => item);
  const root = createRootRoute({ component: () => <Outlet /> });
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: VideoDetailScreen,
  });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    validateSearch: (search: Record<string, unknown>) =>
      search as { restart?: string; source?: string; audio?: string; subtitle?: string },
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
  return { ...fetch, router };
}

async function renderPlayerRoute(
  item: Record<string, unknown> | ((source: string | null) => Record<string, unknown>),
  entry: string,
  options = {},
) {
  const fetch = installFetch(typeof item === "function" ? item : () => item, options);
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
  return { ...view, ...fetch, router };
}

beforeEach(() => {
  hls.sources.length = 0;
  hls.instances.length = 0;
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

describe("VideoDetailScreen remembered languages", () => {
  it("shows the server-resolved tracks on open without extracting subtitles", async () => {
    const { subtitleRequests } = await renderDetail({
      ...languageTracks,
      audio_track_index: 2,
      subtitle_track_index: 4,
    });
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("Japanese");
    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("English");
    await act(async () => {});
    expect(subtitleRequests).toHaveLength(0);
  });

  it("saves each pick and carries an explicit off to the player", async () => {
    const { calls, router } = await renderDetail({
      ...languageTracks,
      subtitle_track_index: 4,
    });
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    await waitFor(() =>
      expect(preferenceCalls(calls).some((call) => (call.body as { audio_language?: string }).audio_language === "jpn")).toBe(true),
    );
    const audioCall = preferenceCalls(calls).find(
      (call) => (call.body as { audio_language?: string }).audio_language === "jpn",
    )!;
    expect(audioCall.url.searchParams.get("show")).toBe("film:movie-1");

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Spanish" }));
    await waitFor(() =>
      expect(preferenceCalls(calls).some((call) => (call.body as { subtitle_language?: string }).subtitle_language === "spa")).toBe(true),
    );

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    await waitFor(() =>
      expect(preferenceCalls(calls).some((call) => (call.body as { subtitle_language?: string }).subtitle_language === "off")).toBe(true),
    );

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({ audio: "2", subtitle: "off" });
  });

  it("keeps working when remembering a pick fails", async () => {
    installFetch(
      () => ({ ...languageTracks, subtitle_track_index: 4 }),
      { preferenceStatus: () => 500 },
    );
    const root = createRootRoute({ component: () => <Outlet /> });
    const detail = createRoute({
      getParentRoute: () => root,
      path: "/library/video/$libraryId/$itemId",
      component: VideoDetailScreen,
    });
    const play = createRoute({
      getParentRoute: () => root,
      path: "/play/$libraryId/$itemId",
      validateSearch: (search: Record<string, unknown>) => search as { subtitle?: string },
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
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("Japanese");
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
  });
});

describe("VideoPlayerScreen server-resolved tracks", () => {
  it("starts on the server-resolved audio and subtitle when the address names none", async () => {
    const { container } = await renderPlayerRoute(
      { ...languageTracks, audio_track_index: 2, subtitle_track_index: 4 },
      "/play/films/movie-1",
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    expect(container.querySelector('track[id="4"]')).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "English" }).getAttribute("aria-checked")).toBe("true");
  });

  it("lets explicit subtitle=off win over a subtitle default", async () => {
    await renderPlayerRoute(
      { ...languageTracks, audio_track_index: 2, subtitle_track_index: 4 },
      "/play/films/movie-1?subtitle=off",
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");
  });

  it("keeps old audio and subtitle addresses working over the server-resolved tracks", async () => {
    await renderPlayerRoute(
      { ...languageTracks, audio_track_index: 2, subtitle_track_index: 4 },
      "/play/films/movie-1?audio=1&subtitle=3",
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Spanish" }).getAttribute("aria-checked")).toBe("true");
  });

  it("saves player picks, including Off, and keeps playing when the save fails", async () => {
    let status = 200;
    const { calls } = await renderPlayerRoute(
      { ...languageTracks, audio_track_index: 1, subtitle_track_index: 4 },
      "/play/films/movie-1",
      { preferenceStatus: () => status },
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    await waitFor(() =>
      expect(preferenceCalls(calls).some((call) => (call.body as { audio_language?: string }).audio_language === "jpn")).toBe(true),
    );
    expect(preferenceCalls(calls).every((call) => call.url.searchParams.get("show") === "film:movie-1")).toBe(true);
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    await waitFor(() =>
      expect(preferenceCalls(calls).some((call) => (call.body as { subtitle_language?: string }).subtitle_language === "off")).toBe(true),
    );

    status = 500;
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "English 5.1" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
  });

  it("starts a direct-playable item on the converted stream when the address asks for another audio", async () => {
    await renderPlayerRoute(
      {
        ...languageTracks,
        stream_url: "/videos/films/movie-1/Film.mp4",
        hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
        audio_track_index: 1,
        subtitle_track_index: 4,
      },
      "/play/films/movie-1?audio=2",
    );
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    expect(hls.sources).not.toContain("/api/video-hls/films/movie-1/1/index.m3u8");
  });

  it("offers the audio menu on a direct-playable item and uses HLS for another picked track", async () => {
    const { calls, container } = await renderPlayerRoute(
      {
        ...languageTracks,
        stream_url: "/videos/films/movie-1/Film.mp4",
        hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
        audio_track_index: 1,
        subtitle_track_index: 4,
      },
      "/play/films/movie-1",
    );
    await waitFor(() =>
      expect(container.querySelector("video")?.getAttribute("src")).toBe("/videos/films/movie-1/Film.mp4"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    await waitFor(() =>
      expect(
        preferenceCalls(calls).some(
          (call) => (call.body as { audio_language?: string }).audio_language === "jpn",
        ),
      ).toBe(true),
    );
  });

  for (const pausedInitially of [true, false]) {
    it(`keeps the playhead and ${pausedInitially ? "paused" : "playing"} state across a version switch with different audio indexes`, async () => {
      const versions = [
        { id: "src-a", label: "Version A" },
        { id: "src-b", label: "Version B" },
      ];
      const versionA = { ...languageTracks, audio_track_index: 1, subtitle_track_index: 4, versions };
      const versionB = { ...languageTracks, audio_track_index: 2, subtitle_track_index: 4, versions };
      const { calls, container, router } = await renderPlayerRoute(
        (source) => (source === "src-b" ? versionB : versionA),
        "/play/films/movie-1?source=src-a",
      );
      await waitFor(() =>
        expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-a"),
      );
      const video = container.querySelector("video")!;
      const media = stubMedia(video);
      act(() => hls.instances.at(-1)!.emit("manifestParsed"));
      await act(async () => {});
      media.play.mockClear();
      media.setPaused(pausedInitially);
      media.setTime(420);

      fireEvent.click(screen.getByRole("button", { name: "Version" }));
      fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
      await waitFor(() => expect(router.state.location.search).toMatchObject({ source: "src-b" }));
      await waitFor(() =>
        expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8?source=src-b"),
      );
      expect(hls.sources).not.toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-b");
      expect(hls.sources.filter((source) => source.includes("?source=src-b"))).toHaveLength(1);
      act(() => hls.instances.at(-1)!.emit("manifestParsed"));
      await act(async () => {});
      expect(media.getTime()).toBe(420);
      expect(media.play).toHaveBeenCalledTimes(pausedInitially ? 0 : 1);
      expect(preferenceCalls(calls)).toHaveLength(0);
    });
  }

  it("never saves the automatic first choice or a version switch", async () => {
    const versioned = {
      ...languageTracks,
      audio_track_index: 1,
      subtitle_track_index: 4,
      versions: [
        { id: "src-a", label: "Version A" },
        { id: "src-b", label: "Version B" },
      ],
    };
    const { calls, router } = await renderPlayerRoute(versioned, "/play/films/movie-1?source=src-a");
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-a"),
    );
    expect(preferenceCalls(calls)).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: "Version" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
    await waitFor(() => expect(router.state.location.search).toMatchObject({ source: "src-b" }));
    await waitFor(() =>
      expect(hls.sources.some((source) => source.includes("?source=src-b"))).toBe(true),
    );
    expect(preferenceCalls(calls)).toHaveLength(0);
  });

  it("never saves a pick on automatic stream recovery", async () => {
    const calls: FetchCall[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
        const url = new URL(String(input), "http://localhost");
        calls.push({ url, method: init.method ?? "GET", body: init.body });
        return json({});
      }),
    );
    const { container } = render(
      <VideoPlayback
        libraryId="films"
        itemId="movie-1"
        title="Overdrive"
        mediaRevision="rev-1"
        streamUrl="/videos/films/movie-1/Film.mp4"
        hlsUrl={undefined}
        preferenceKey="film:movie-1"
        positionSeconds={0}
        durationSeconds={6000}
        audioTracks={languageTracks.audio_streams}
        subtitleTracks={languageTracks.subtitle_streams}
        defaultAudioIndex={1}
        onBack={() => {}}
        onOpenDetail={() => {}}
      />,
    );
    const video = container.querySelector("video")!;
    Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: 0 });
    video.play = vi.fn(() => Promise.resolve()) as unknown as HTMLVideoElement["play"];
    act(() => {
      video.dispatchEvent(new Event("loadedmetadata"));
    });
    await act(async () => {});
    act(() => {
      video.dispatchEvent(new Event("playing"));
      video.dispatchEvent(new Event("error"));
    });
    await act(async () => {});
    expect(screen.queryByText("Playback stopped. Try again.")).toBeNull();
    expect(preferenceCalls(calls)).toHaveLength(0);
  });

  it("does not let a stale detail refetch overwrite a mid-play pick for the same version", async () => {
    installFetch(() => ({ ...languageTracks, audio_track_index: 1, subtitle_track_index: 4 }));
    const props = {
      libraryId: "films",
      itemId: "movie-1",
      title: "Overdrive",
      mediaRevision: "rev-1",
      streamUrl: undefined,
      hlsUrl: "/api/video-hls/films/movie-1/1/index.m3u8",
      preferenceKey: "film:movie-1",
      positionSeconds: 0,
      durationSeconds: 6000,
      audioTracks: languageTracks.audio_streams,
      subtitleTracks: languageTracks.subtitle_streams,
      defaultSubtitleIndex: 4,
      onBack: () => {},
      onOpenDetail: () => {},
    };
    const { rerender } = render(<VideoPlayback {...props} defaultAudioIndex={1} />);
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/2/index.m3u8"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "English 5.1" }));
    await waitFor(() =>
      expect(hls.sources.at(-1)).toBe("/api/video-hls/films/movie-1/1/index.m3u8"),
    );

    // A stale refetch from the first saved pick answers the server's remembered language (2).
    rerender(<VideoPlayback {...props} defaultAudioIndex={2} />);
    await act(async () => {});
    expect(hls.sources.at(-1)).toBe("/api/video-hls/films/movie-1/1/index.m3u8");
  });
});
