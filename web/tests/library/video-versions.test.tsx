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

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

const baseItem = {
  id: "movie-1",
  title: "Overdrive",
  revision: "rev-1",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  audio_streams: [{ index: 1, default: true }],
};

async function renderFlow(item: Record<string, unknown>) {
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
  const root = createRootRoute({ component: () => <Outlet /> });
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: VideoDetailScreen,
  });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    validateSearch: (search: Record<string, unknown>) => search as { restart?: string; source?: string },
    component: VideoPlayerScreen,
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
  return { router };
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

describe("Jellyfin video version picker", () => {
  it("selects the second version and passes its source to the play route and player HLS URL", async () => {
    const { router } = await renderFlow({
      ...baseItem,
      versions: [
        { id: "src-qhd", label: "✨ QHD · Overdrive" },
        { id: "src-1080", label: "1080p WEB-DL" },
      ],
    });
    expect(await screen.findByText("Overdrive")).toBeTruthy();
    const trigger = screen.getByRole("button", { name: "Version" });
    expect(trigger.textContent).toContain("✨ QHD · Overdrive");
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole("menuitemradio", { name: /1080p WEB-DL/ }));
    expect(screen.getByRole("button", { name: "Version" }).textContent).toContain("1080p WEB-DL");
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-1080"),
    );
    expect(router.state.location.pathname).toBe("/play/films/movie-1");
    expect(router.state.location.search).toMatchObject({ source: "src-1080" });
  });

  it("plays the first version by default", async () => {
    await renderFlow({
      ...baseItem,
      versions: [
        { id: "src-qhd", label: "✨ QHD · Overdrive" },
        { id: "src-1080", label: "1080p WEB-DL" },
      ],
    });
    expect(await screen.findByText("Overdrive")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-qhd"),
    );
  });

  it("carries the chosen source through From the start", async () => {
    await renderFlow({
      ...baseItem,
      progress: { position_seconds: 1200, duration_seconds: 6000 },
      versions: [
        { id: "src-qhd", label: "✨ QHD · Overdrive" },
        { id: "src-1080", label: "1080p WEB-DL" },
      ],
    });
    expect(await screen.findByText("Overdrive")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Version" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: /1080p WEB-DL/ }));
    fireEvent.click(screen.getByRole("button", { name: "Start from the beginning" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8?source=src-1080"),
    );
  });

  it("shows no version selector for a single-source item and keeps the old URL", async () => {
    await renderFlow(baseItem);
    expect(await screen.findByText("Overdrive")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Version" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/films/movie-1/1/index.m3u8"));
    expect(hls.sources[0]).not.toContain("source=");
  });
});
