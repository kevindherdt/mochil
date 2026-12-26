import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { fetchVideoDetail } from "../../src/features/library/api/mediaDetail";
import { ShowDetailScreen } from "../../src/features/library/screens/ShowDetailScreen";
import { VideoDetailScreen } from "../../src/features/library/screens/VideoDetailScreen";

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

async function renderAt(
  initialEntry: string,
  path: string,
  component: () => React.ReactElement,
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
) {
  vi.stubGlobal("fetch", vi.fn(fetchImpl));
  const root = createRootRoute({ component: () => <Outlet /> });
  const route = createRoute({ getParentRoute: () => root, path, component });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

function videoFetch(libraryId: string) {
  return (input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
      return Promise.resolve(
        json(
          [
            {
              id: "movie-1",
              title: "Dune",
              year: 2024,
              revision: "etag-movie-1",
              artwork_url: `/api/video-artwork/${libraryId}/movie-1`,
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

function showFetch(libraryId: string) {
  return (input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === libraryId) {
      return Promise.resolve(
        json(
          [
            {
              name: "Foundation",
              source_name: "series-1",
              item_id: "series-1",
              count: 2,
              seasons: [{ number: 1, count: 2 }],
              artwork_url: `/api/video-artwork/${libraryId}/series-1`,
              year: 2021,
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    }
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
      return Promise.resolve(json([], { "X-Total-Count": "0" }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Jellyfin library detail screens", () => {
  it("fetches a Jellyfin video detail with the item parameter in one request", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-tv";
    const fetchSpy = vi.fn((input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      expect(url.pathname).toBe("/api/videos");
      expect(url.searchParams.get("library")).toBe(libraryId);
      expect(url.searchParams.get("item")).toBe("episode-1");
      expect(url.searchParams.get("offset")).toBeNull();
      expect(url.searchParams.get("limit")).toBeNull();
      return Promise.resolve(
        json(
          [
            {
              id: "episode-1",
              title: "Pilot",
              show: "series-1",
              season: 1,
              episode: 1,
              overview: "Pilot overview",
              hls_url: `/api/video-hls/${libraryId}/episode-1/2/index.m3u8`,
              artwork_url: `/api/video-artwork/${libraryId}/episode-1`,
              revision: "etag-episode-1",
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    });
    vi.stubGlobal("fetch", fetchSpy);

    const detail = await fetchVideoDetail(libraryId, "episode-1");
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(detail?.id).toBe("episode-1");
    expect(detail?.title).toBe("Pilot");
    expect(detail?.hls_url).toBe(`/api/video-hls/${libraryId}/episode-1/2/index.m3u8`);
  });

  it("renders an episode fetched with the item parameter with metadata, star and Play", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-tv";
    const fetchSpy = vi.fn((input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (
        url.pathname === "/api/videos" &&
        url.searchParams.get("library") === libraryId &&
        url.searchParams.get("item") === "episode-1"
      ) {
        return Promise.resolve(
          json(
            [
              {
                id: "episode-1",
                title: "Episode Two",
                show: "series-1",
                season: 1,
                episode: 2,
                episode_title: "Episode Two",
                overview: "Episode overview",
                year: 2024,
                favorite: true,
                revision: "etag-episode-1",
                artwork_url: `/api/video-artwork/${libraryId}/episode-1`,
                hls_url: `/api/video-hls/${libraryId}/episode-1/2/index.m3u8`,
              },
            ],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });
    vi.stubGlobal("fetch", fetchSpy);
    const root = createRootRoute({ component: () => <Outlet /> });
    const route = createRoute({ getParentRoute: () => root, path: "/library/video/$libraryId/$itemId", component: VideoDetailScreen });
    const router = createRouter({
      routeTree: root.addChildren([route]),
      history: createMemoryHistory({ initialEntries: [`/library/video/${libraryId}/episode-1`] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Episode Two")).toBeTruthy();
    expect(screen.getByText("Episode overview")).toBeTruthy();
    expect(screen.getByText("2024")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Remove from favorites" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Play" })).toBeTruthy();
    const detailCall = fetchSpy.mock.calls.find(([input]) => {
      const url = new URL(String(input), "http://localhost");
      return url.pathname === "/api/videos" && url.searchParams.get("item") === "episode-1";
    });
    expect(detailCall).toBeTruthy();
  });

  it("hides the TMDB match pencil on a Jellyfin movie", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-movies";
    await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      videoFetch(libraryId),
    );
    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "More actions" })).toBeNull();
  });

  it("keeps the TMDB match in the More menu on a Mochil movie library", async () => {
    await renderAt(
      "/library/video/movies/movie-1",
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      videoFetch("movies"),
    );
    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "More actions" }));
    const match = screen.getByRole("menuitemradio", { name: "Fix the TMDB match" });
    expect(match).toBeTruthy();
    fireEvent.click(match);
    expect(await screen.findByText("Match film to TMDB")).toBeTruthy();
  });

  it("hides the TMDB match on a Jellyfin show", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-tv";
    await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch(libraryId),
    );
    expect(await screen.findByText("Foundation")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "More actions" })).toBeNull();
  });

  it("keeps the TMDB match in the More menu on a Mochil TV library", async () => {
    await renderAt(
      "/library/show/tv/series-1",
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch("tv"),
    );
    expect(await screen.findByText("Foundation")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "More actions" }));
    const match = screen.getByRole("menuitemradio", { name: "Fix the TMDB match" });
    expect(match).toBeTruthy();
    fireEvent.click(match);
    expect(await screen.findByText("Match series to TMDB")).toBeTruthy();
  });
});
