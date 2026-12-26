// tests/library/detail-pages.test.tsx — the 24 Dec 2026 detail-page redesign contract.
//
// Checks the shared detail header on movie, episode, show and book pages, the three artwork fallbacks, the single
// round primary action (accessible name states resume time or start) and the icon-only action rule, the show's
// season tabs and wide-thumbnail episode rows (time left / Watched / watched toggle), book Read link, and the
// loading skeleton's presence before data arrives.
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
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { AudioDetailScreen } from "../../src/features/library/screens/AudioDetailScreen";
import { BookDetailScreen } from "../../src/features/library/screens/BookDetailScreen";
import { ShowDetailScreen } from "../../src/features/library/screens/ShowDetailScreen";
import { VideoDetailScreen } from "../../src/features/library/screens/VideoDetailScreen";
import { PlayerProvider } from "../../src/features/player/PlayerContext";

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

async function renderAt(
  initialEntry: string,
  path: string,
  component: () => ReactElement,
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
  extraRoutes: { path: string; component: () => ReactElement }[] = [],
) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const routes = [createRoute({ getParentRoute: () => root, path, component }), ...extraRoutes.map((extra) => createRoute({ getParentRoute: () => root, path: extra.path, component: extra.component }))];
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { ...view, router, fetchSpy };
}

function primaryElements(container: HTMLElement): Element[] {
  return [...container.querySelectorAll("[class*='primary']")].filter(
    (element) => element.tagName === "BUTTON" || element.tagName === "A",
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const movie = {
  id: "movie-1",
  title: "Overdrive",
  year: 2024,
  revision: "rev-1",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  artwork_url: "/api/video-artwork/films/movie-1",
  backdrop_url: "/api/video-artwork/films/movie-1?kind=backdrop",
  overview: "A driver crosses the city in one night.",
  progress: { position_seconds: 1200, duration_seconds: 6000 },
};

function movieFetch(libraryId: string, item: Record<string, unknown>) {
  return (input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
      return Promise.resolve(json([item], { "X-Total-Count": "1" }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

describe("movie and episode detail pages", () => {
  it("renders the movie header with real backdrop, one round resume action, ring, facts and icon-only actions", async () => {
    const { container, router } = await renderAt(
      "/library/video/films/movie-1",
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch("films", movie),
      [{ path: "/play/$libraryId/$itemId", component: () => <p>player stub</p> }],
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Overdrive" })).toBeTruthy();
    const header = container.querySelector("[data-detail-header]");
    expect(header).not.toBeNull();
    expect(container.querySelector('[data-detail-backdrop="image"]')).not.toBeNull();
    expect(container.querySelector("[data-detail-backdrop-image]")?.getAttribute("src")).toBe(
      movie.backdrop_url,
    );

    const primary = screen.getByRole("button", { name: "Resume at 20:00" });
    expect(primary.textContent?.trim()).toBe("");
    expect(primary.querySelector("svg[viewBox='0 0 46 46']")).toBeTruthy();
    expect(primaryElements(container)).toHaveLength(1);
    expect(primaryElements(container)[0]).toBe(primary);

    expect(screen.getByText("1 h 20 min left")).toBeTruthy();
    expect(screen.getByText("2024")).toBeTruthy();
    const restart = screen.getByRole("button", { name: "Start from the beginning" });
    expect(restart.textContent?.trim()).toBe("");
    expect(screen.getByRole("button", { name: "Mark as watched" })).toBeTruthy();

    // The only worded action lives inside the More menu.
    expect(screen.queryByRole("button", { name: /From the start|Play/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "More actions" }));
    expect(screen.getByRole("menuitemradio", { name: "Fix the TMDB match" })).toBeTruthy();

    fireEvent.click(primary);
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
  });

  it("carries restart=1 from the restart icon", async () => {
    const { router } = await renderAt(
      "/library/video/films/movie-1",
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch("films", movie),
      [{ path: "/play/$libraryId/$itemId", component: () => <p>player stub</p> }],
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Overdrive" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Start from the beginning" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/films/movie-1"));
    expect(router.state.location.search).toMatchObject({ restart: "1" });
  });

  it("uses the shared header on an episode with its show, season/episode and time left facts", async () => {
    const episode = {
      id: "episode-2",
      title: "Episode Two",
      show: "Foundation",
      season: 1,
      episode: 2,
      year: 2024,
      revision: "rev-ep",
      duration_seconds: 1800,
      hls_url: "/api/video-hls/tv/episode-2/1/index.m3u8",
      artwork_url: "/api/video-artwork/tv/episode-2",
      progress: { position_seconds: 900, duration_seconds: 1800 },
      overview: "Episode overview",
    };
    const { container } = await renderAt(
      "/library/video/tv/episode-2",
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch("tv", episode),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Episode Two" })).toBeTruthy();
    expect(container.querySelector("[data-detail-header]")).not.toBeNull();
    expect(container.querySelector('[data-detail-backdrop="poster"]')).not.toBeNull();
    expect(screen.getByText("Foundation")).toBeTruthy();
    expect(screen.getByText("S1 · E2")).toBeTruthy();
    expect(screen.getByText("15 min left")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Resume at 15:00" }).textContent?.trim()).toBe("");
    expect(primaryElements(container)).toHaveLength(1);
  });

  it("shows the loading skeleton in the header's shape before the request resolves", async () => {
    vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>(() => {})));
    const root = createRootRoute({ component: () => <Outlet /> });
    const route = createRoute({
      getParentRoute: () => root,
      path: "/library/video/$libraryId/$itemId",
      component: VideoDetailScreen,
    });
    const router = createRouter({
      routeTree: root.addChildren([route]),
      history: createMemoryHistory({ initialEntries: ["/library/video/films/movie-1"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(container.querySelector("[data-detail-skeleton]")).not.toBeNull());
    expect(container.querySelector("[data-detail-skeleton] section")).not.toBeNull();
    expect(container.querySelector("[data-detail-more-skeleton]")).not.toBeNull();
  });
});

const show = {
  name: "Foundation",
  source_name: "series-1",
  item_id: "series-1",
  count: 3,
  year: 2021,
  artwork_url: "/api/video-artwork/tv/series-1",
  backdrop_url: "/api/video-artwork/tv/series-1?kind=backdrop",
  overview: "A mathematician predicts the end of an empire.",
  seasons: [
    { number: 1, count: 2 },
    { number: 2, count: 1 },
  ],
};

const showEpisodeOne = {
  id: "ep-1",
  title: "Pilot",
  episode: 1,
  season: 1,
  overview: "The first one.",
  duration_seconds: 2400,
  artwork_url: "/api/video-artwork/tv/ep-1",
  progress: { position_seconds: 1200, duration_seconds: 2400 },
};

const showEpisodeTwo = {
  id: "ep-2",
  title: "Second",
  episode: 2,
  season: 1,
  overview: "The second one.",
  duration_seconds: 2700,
  artwork_url: "/api/video-artwork/tv/ep-2",
  progress: { position_seconds: 2700, duration_seconds: 2700, finished: true },
};

const showEpisodeThree = {
  id: "ep-3",
  title: "Third",
  episode: 1,
  season: 2,
  overview: "The other season.",
  duration_seconds: 1800,
  artwork_url: "/api/video-artwork/tv/ep-3",
};

function showFetch(libraryId: string, showItem: Record<string, unknown>, seasons: Record<string, unknown[]> = { "1": [showEpisodeOne, showEpisodeTwo], "2": [showEpisodeThree] }) {
  return (input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === libraryId) {
      return Promise.resolve(json([showItem], { "X-Total-Count": "1" }));
    }
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
      const season = url.searchParams.get("season");
      const items = season === null ? [...(seasons["1"] ?? []), ...(seasons["2"] ?? [])] : (seasons[season] ?? []);
      return Promise.resolve(json(items, { "X-Total-Count": String(items.length) }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

describe("show detail page", () => {
  it("renders the shared header, resume action, season tabs and wide-thumbnail episode rows", async () => {
    const { container } = await renderAt(
      "/library/show/tv/series-1",
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch("tv", show, { "1": [showEpisodeOne, showEpisodeTwo], "2": [showEpisodeThree] }),
      [{ path: "/play/$libraryId/$itemId", component: () => <p>player stub</p> }],
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Foundation" })).toBeTruthy();
    expect(container.querySelector("[data-detail-header]")).not.toBeNull();
    expect(container.querySelector('[data-detail-backdrop="image"]')).not.toBeNull();
    expect(screen.getByText("2021")).toBeTruthy();
    expect(screen.getByText("3 episodes")).toBeTruthy();

    const primary = await screen.findByRole("button", { name: "Resume at 20:00" });
    expect(screen.getAllByText("20 min left").length).toBeGreaterThanOrEqual(1);
    expect(primary.textContent?.trim()).toBe("");
    expect(primary.querySelector("svg[viewBox='0 0 46 46']")).toBeTruthy();
    expect(primaryElements(container)).toHaveLength(1);
    expect(await screen.findByRole("button", { name: "Start from the beginning" })).toBeTruthy();

    const tabs = screen.getByRole("tablist", { name: "Seasons" });
    expect(tabs).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Season 1" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByRole("tab", { name: "Season 2" }).getAttribute("aria-selected")).toBe("false");

    expect(await screen.findByText("Pilot")).toBeTruthy();
    expect(screen.getByText("Second")).toBeTruthy();
    expect(screen.getByText("1.")).toBeTruthy();
    expect(screen.getByText("The first one.")).toBeTruthy();
    expect(screen.getByText("Watched")).toBeTruthy();
    expect(screen.getAllByText("20 min left").length).toBeGreaterThanOrEqual(1);
    expect(container.querySelectorAll("[data-artwork-ratio='16x9']").length).toBeGreaterThanOrEqual(2);
    expect(screen.getByRole("button", { name: "Mark Pilot as watched" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Mark Second as unwatched" })).toBeTruthy();

    fireEvent.click(screen.getByRole("tab", { name: "Season 2" }));
    expect(await screen.findByText("Third")).toBeTruthy();
    expect(screen.queryByText("Pilot")).toBeNull();
  });

  it("starts the resumable episode and its restart from the header action", async () => {
    const { router } = await renderAt(
      "/library/show/tv/series-1",
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch("tv", show, { "1": [showEpisodeOne, showEpisodeTwo], "2": [showEpisodeThree] }),
      [{ path: "/play/$libraryId/$itemId", component: () => <p>player stub</p> }],
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Foundation" })).toBeTruthy();
    await screen.findByText("Pilot");
    fireEvent.click(screen.getByRole("button", { name: "Start from the beginning" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/play/tv/ep-1"));
    expect(router.state.location.search).toMatchObject({ restart: "1" });
  });

  it("reserves the header and season-tab row in the loading shape before the show arrives", async () => {
    vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>(() => {})));
    const root = createRootRoute({ component: () => <Outlet /> });
    const route = createRoute({
      getParentRoute: () => root,
      path: "/library/show/$libraryId/$itemId",
      component: ShowDetailScreen,
    });
    const router = createRouter({
      routeTree: root.addChildren([route]),
      history: createMemoryHistory({ initialEntries: ["/library/show/tv/series-1"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(container.querySelector("[data-detail-skeleton]")).not.toBeNull());
    expect(container.querySelector("[data-detail-more-skeleton]")).not.toBeNull();
    expect(container.querySelector("[data-filter-chips-loading]")).not.toBeNull();
    expect(container.querySelector("[data-episode-list-loading]")).not.toBeNull();
  });

  it("uses a menu for seasons when there are many", async () => {
    const manySeasons = {
      ...show,
      seasons: Array.from({ length: 8 }, (_, index) => ({ number: index + 1, count: 1 })),
    };
    const seasonMap: Record<string, unknown[]> = {};
    for (let number = 1; number <= 8; number += 1) {
      seasonMap[String(number)] = [{ ...showEpisodeOne, id: `ep-s${number}`, episode: number, season: number, title: `Episode ${number}` }];
    }
    await renderAt(
      "/library/show/tv/series-1",
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch("tv", manySeasons, seasonMap),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Foundation" })).toBeTruthy();
    expect(screen.queryByRole("tablist", { name: "Seasons" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Season" }));
    expect(screen.getByRole("menuitemradio", { name: "Season 8" })).toBeTruthy();
  });

  it("lists an episode by its server episode title, lets a manual title win, and keeps the stored title as fallback", async () => {
    const episodes = [
      {
        id: "ep-title",
        title: "Harbour Lights - S01E01 - Arrival WEBRip-1080p",
        episode: 1,
        season: 1,
        episode_title: "Arrival",
        duration_seconds: 1200,
        artwork_url: "/api/video-artwork/tv/ep-title",
      },
      {
        id: "ep-manual",
        title: "Harbour Lights - S01E02 - Raw WEBRip-1080p",
        episode: 2,
        season: 1,
        episode_title: "Second",
        metadata_override: { title: "My Own Title" },
        duration_seconds: 1200,
        artwork_url: "/api/video-artwork/tv/ep-manual",
      },
      {
        id: "ep-stored",
        title: "Stored Title",
        episode: 3,
        season: 1,
        duration_seconds: 1200,
        artwork_url: "/api/video-artwork/tv/ep-stored",
      },
    ];
    const { container } = await renderAt(
      "/library/show/tv/series-1",
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch("tv", show, { "1": episodes }),
    );

    expect(await screen.findByText("Arrival")).toBeTruthy();
    expect(screen.queryByText(/Harbour Lights - S01E01/)).toBeNull();
    expect(container.textContent).not.toContain("Harbour Lights - S01E01 - Arrival WEBRip-1080p");
    const arrivalButtons = screen.getAllByRole("button", { name: /Arrival/ });
    expect(arrivalButtons.length).toBeGreaterThanOrEqual(2);
    expect(screen.getByRole("button", { name: "Mark Arrival as watched" })).toBeTruthy();

    expect(screen.getByText("My Own Title")).toBeTruthy();
    expect(screen.queryByText("Raw WEBRip-1080p")).toBeNull();
    expect(screen.getByRole("button", { name: "Mark My Own Title as watched" })).toBeTruthy();

    expect(screen.getByText("Stored Title")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Mark Stored Title as watched" })).toBeTruthy();
  });
});

describe("book detail page", () => {
  const longBlurb =
    "<p>A long description that goes on and on about the harbour, the island, the translator, the letters, the winter and everything that happened after she returned to the place where she had learned to speak as a child, and nobody would say her name.</p>";

  function bookFetch(overrides: Record<string, unknown> = {}) {
    return (input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/books/books/b0") {
        return Promise.resolve(
          json({
            id: "b0",
            title: "Book 0",
            authors: ["Ada Ferreira"],
            series: "Harbour Saga",
            series_index: 2,
            library_id: "books",
            library_kind: "books",
            format: "epub",
            publisher: "Press",
            published: "2020-01-01",
            description: longBlurb,
            cover_url: "/covers/b0",
            read_url: "/reader/books/b0",
            reading_progress: { fraction: 0.25, updated_at: 1 },
            ...overrides,
          }),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    };
  }

  it("uses the shared header, poster fallback, round Continue reading link and facts links", async () => {
    const { container } = await renderAt(
      "/library/book/books/b0",
      "/library/book/$libraryId/$bookId",
      BookDetailScreen,
      bookFetch(),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Book 0" })).toBeTruthy();
    expect(container.querySelector("[data-detail-header]")).not.toBeNull();
    expect(container.querySelector('[data-detail-backdrop="poster"]')).not.toBeNull();
    expect(container.querySelector("[data-detail-backdrop-poster]")?.getAttribute("src")).toBe("/covers/b0");

    const read = screen.getByRole("link", { name: "Continue reading" });
    expect(read.textContent?.trim()).toBe("");
    expect(read.getAttribute("href")).toContain("/reader/books/b0?return=");
    expect(read.querySelector("svg[viewBox='0 0 46 46']")).toBeTruthy();
    expect(primaryElements(container)).toHaveLength(1);
    expect(primaryElements(container)[0]).toBe(read);
    fireEvent.mouseEnter(read);
    expect(screen.getByRole("tooltip").textContent).toBe("Continue reading");
    fireEvent.mouseLeave(read);

    expect(screen.getByText("75% left")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Ada Ferreira" }).getAttribute("href")).toContain("view=authors");
    expect(screen.getByRole("link", { name: "Harbour Saga" }).getAttribute("href")).toContain("view=series");

    const more = screen.getByRole("button", { name: "More" });
    fireEvent.click(more);
    expect(screen.getByRole("button", { name: "Less" })).toBeTruthy();
  });

  it("starts fresh books with Read and falls back to the theme gradient without artwork", async () => {
    const { container } = await renderAt(
      "/library/book/books/b0",
      "/library/book/$libraryId/$bookId",
      BookDetailScreen,
      bookFetch({ cover_url: "", reading_progress: undefined, description: "Short.", backdrop_url: undefined }),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Book 0" })).toBeTruthy();
    expect(container.querySelector('[data-detail-backdrop="gradient"]')).not.toBeNull();
    expect(container.querySelector("[data-detail-backdrop-gradient]")).not.toBeNull();
    expect(screen.getByRole("link", { name: "Read" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "More" })).toBeNull();
  });
});

describe("audio detail page shares the header", () => {
  function audioFetch(item: Record<string, unknown>) {
    return (input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json([]));
      if (url.pathname === "/api/audio") {
        return Promise.resolve(json([item], { "X-Total-Count": "1" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    };
  }

  it("renders the blurred-poster header, one round primary action and a download icon when the server sends one", async () => {
    function AudioWithPlayer() {
      return (
        <PlayerProvider>
          <AudioDetailScreen />
        </PlayerProvider>
      );
    }
    const { container } = await renderAt(
      "/library/audio/audiobooks/book-1",
      "/library/audio/$libraryId/$itemId",
      AudioWithPlayer,
      audioFetch({
        id: "book-1",
        title: "The Long Read",
        artist: "Ada Ferreira",
        container: "M4B",
        artwork_url: "/covers/audio-1",
        stream_url: "/stream/audio-1",
        download_url: "/stream/audio-1?download=1",
        duration_seconds: 3600,
        progress: { position_seconds: 900, duration_seconds: 3600 },
        description: "An audiobook.",
      }),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "The Long Read" })).toBeTruthy();
    expect(container.querySelector("[data-detail-header]")).not.toBeNull();
    expect(container.querySelector('[data-detail-backdrop="poster"]')).not.toBeNull();

    const primary = screen.getByRole("button", { name: "Resume at 15:00" });
    expect(primary.textContent?.trim()).toBe("");
    expect(primaryElements(container)).toHaveLength(1);
    expect(primaryElements(container)[0]).toBe(primary);
    expect(screen.getByText("Ada Ferreira")).toBeTruthy();
    expect(screen.getByText("M4B")).toBeTruthy();
    expect(screen.getByText("45 min left")).toBeTruthy();
    const download = screen.getByRole("link", { name: "Download" });
    expect(download.getAttribute("href")).toBe("/stream/audio-1?download=1");
    expect(download.textContent?.trim()).toBe("");
  });
});
