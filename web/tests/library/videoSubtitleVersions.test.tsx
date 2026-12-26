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
const { VideoPlayback } = await import("../../src/features/library/VideoPlayback");

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

const versionA = {
  id: "movie-1",
  title: "Overdrive",
  revision: "rev-a",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  versions: [
    { id: "src-a", label: "Version A" },
    { id: "src-b", label: "Version B" },
  ],
  audio_streams: [{ index: 1, language: "eng", default: true }],
  subtitle_streams: [{ index: 3, language: "spa", text: true }],
};

const versionB = {
  ...versionA,
  revision: "rev-b",
  audio_streams: [{ index: 2, language: "jpn", default: true }],
  subtitle_streams: [{ index: 5, language: "fra", text: true }],
};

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

describe("subtitle version selection", () => {
  it("reloads the detail tracks for the chosen version and starts the chosen subtitle early", async () => {
    const fetchSpy = vi.fn((input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/videos" && url.searchParams.get("library") === "films") {
        const source = url.searchParams.get("source");
        return Promise.resolve(json([source === "src-b" ? versionB : versionA], { "X-Total-Count": "1" }));
      }
      if (url.pathname.startsWith("/api/video-subtitles/")) {
        return Promise.resolve(new Response("WEBVTT\n", { status: 200, headers: { "Content-Type": "text/vtt" } }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });
    vi.stubGlobal("fetch", fetchSpy);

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
    const initialCalls = fetchSpy.mock.calls.map(([input]) => new URL(String(input), "http://localhost"));
    expect(initialCalls.some((url) => url.searchParams.get("source") !== null)).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Version" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/videos" && url.searchParams.get("source") === "src-b";
        }),
      ).toBe(true),
    );
    await waitFor(() => expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("Off"));

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "FRA" }));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return (
            url.pathname === "/api/video-subtitles/films/movie-1/5.vtt" &&
            url.searchParams.get("source") === "src-b"
          );
        }),
      ).toBe(true),
    );
  });

  it("puts the chosen version on the player's subtitle tracks and reloads them on a version switch", async () => {
    const { container } = render(
      <VideoPlayback
        libraryId="films"
        itemId="movie-1"
        title="Overdrive"
        mediaRevision="rev-a"
        streamUrl={undefined}
        hlsUrl="/api/video-hls/films/movie-1/1/index.m3u8"
        sourceId="src-a"
        versions={[
          { id: "src-a", label: "Version A" },
          { id: "src-b", label: "Version B" },
        ]}
        positionSeconds={0}
        durationSeconds={6000}
        audioTracks={[{ index: 1, default: true }]}
        subtitleTracks={[{ index: 3, language: "spa", text: true }]}
        initialSubtitleIndex={3}
        onBack={() => {}}
        onOpenDetail={() => {}}
      />,
    );
    await waitFor(() =>
      expect(container.querySelector('track[id="3"]')?.getAttribute("src")).toBe(
        "/api/video-subtitles/films/movie-1/3.vtt?source=src-a",
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: "Version" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Version B" }));
    await waitFor(() =>
      expect(container.querySelector('track[id="3"]')?.getAttribute("src")).toBe(
        "/api/video-subtitles/films/movie-1/3.vtt?source=src-b",
      ),
    );
  });
});
