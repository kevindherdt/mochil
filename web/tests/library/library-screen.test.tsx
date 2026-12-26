import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
// Loads the app router's global `Register` type augmentation (the screen's navigate/search callbacks infer from it).
import type {} from "../../src/app/router";
import { HeaderSlotContext } from "../../src/shell/headerSlot";
import { PlayerProvider } from "../../src/features/player/PlayerContext";
import { LibraryScreen } from "../../src/features/library/screens/LibraryScreen";

function LibraryWithHeader() {
  const [slot, setSlot] = useState<HTMLDivElement | null>(null);
  return (
    <HeaderSlotContext.Provider value={slot}>
      <div ref={setSlot} />
      <LibraryScreen />
    </HeaderSlotContext.Provider>
  );
}

async function renderLibrary(
  url: string,
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryWithHeader });
  const playlists = createRoute({
    getParentRoute: () => root,
    path: "/playlists",
    component: () => <p>Playlists screen</p>,
  });
  const router = createRouter({
    routeTree: root.addChildren([library, playlists]),
    history: createMemoryHistory({ initialEntries: [url] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <PlayerProvider>
        <RouterProvider router={router} />
      </PlayerProvider>
    </QueryClientProvider>,
  );
  return { fetchSpy, router };
}

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.localStorage.clear();
});

describe("LibraryScreen", () => {
  it("shows an error with a retry action when the library list cannot be loaded", async () => {
    const { fetchSpy } = await renderLibrary("/library", () =>
      Promise.resolve(new Response("boom", { status: 500 })),
    );
    expect(await screen.findByText("Something went wrong.")).toBeTruthy();
    const retry = screen.getByRole("button", { name: "Retry" });
    const callsBefore = fetchSpy.mock.calls.length;
    fireEvent.click(retry);
    await waitFor(() => expect(fetchSpy.mock.calls.length).toBeGreaterThan(callsBefore));
  });

  it("sends the search query to /api/series and updates the rendered groups", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 2 }];
    const series = [
      { library_id: "books", library_name: "Books", name: "Dune", count: 1, cover_url: "" },
      { library_id: "books", library_name: "Books", name: "Foundation", count: 1, cover_url: "" },
    ];
    const { fetchSpy } = await renderLibrary("/library?lib=books&view=series", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/series") {
        const q = (url.searchParams.get("q") ?? "").toLowerCase();
        const rows = series.filter((row) => row.name.toLowerCase().includes(q));
        return Promise.resolve(json(rows, { "X-Total-Count": String(rows.length) }));
      }
      if (url.pathname === "/api/books") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.getByText("Foundation")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Search this shelf" }));
    fireEvent.change(screen.getByLabelText("Search this shelf"), { target: { value: "dune" } });
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/series" && url.searchParams.get("q") === "dune";
        }),
      ).toBe(true),
    );
    await waitFor(() => expect(screen.queryByText("Foundation")).toBeNull());
    expect(screen.getByText("Dune")).toBeTruthy();
  });

  it("does not offer podcast status tabs on the shows list that cannot filter by them", async () => {
    const libraries = [{ id: "podcasts", name: "Podcasts", kind: "podcasts", count: 2 }];
    const feeds = [{ id: "f1", title: "Show One", episode_count: 2 }];
    await renderLibrary("/library?lib=podcasts&view=shows", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/podcast-feeds") return Promise.resolve(json(feeds));
      if (url.pathname === "/api/audio") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Show One")).toBeTruthy();
    expect(screen.queryByRole("tab", { name: /Unplayed/ })).toBeNull();
    expect(screen.queryByRole("tab", { name: /Unwatched/ })).toBeNull();
    expect(screen.queryByLabelText("Search this shelf")).toBeNull();
  });

  it("keeps podcast status tabs and their server filter on the episode list", async () => {
    const libraries = [{ id: "podcasts", name: "Podcasts", kind: "podcasts", count: 1 }];
    const { fetchSpy } = await renderLibrary("/library?lib=podcasts", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/audio") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const unplayed = await screen.findByRole("tab", { name: /Unplayed/ });
    expect(screen.queryByRole("tab", { name: /Unwatched/ })).toBeNull();
    fireEvent.click(unplayed);
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/audio" && url.searchParams.get("played") === "unplayed";
        }),
      ).toBe(true),
    );
  });

  it("pages audio shelves with the server cursor so an inserted track does not duplicate the last row", async () => {
    const libraries = [{ id: "music", name: "Music", kind: "music", count: 121 }];
    const tracks = Array.from({ length: 121 }, (_, index) => ({
      id: `t${index}`,
      title: `Track ${index}`,
      stream_url: `/stream/${index}`,
    }));
    const { fetchSpy } = await renderLibrary("/library?lib=music", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/audio") {
        const limit = Number(url.searchParams.get("limit") ?? "120");
        const cursor = url.searchParams.get("cursor");
        const offset = Number(url.searchParams.get("offset") ?? "0");
        let start = offset;
        if (cursor === "a1") {
          const anchor = tracks.findIndex((row) => row.id === "t119");
          start = anchor + 1;
        }
        const rows = tracks.slice(start, start + limit);
        const headers: Record<string, string> = { "X-Total-Count": String(tracks.length) };
        if (cursor === null && rows.length > 0 && start + rows.length < tracks.length) {
          headers["X-Next-Cursor"] = "a1";
        }
        return Promise.resolve(json(rows, headers));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Track 0")).toBeTruthy();
    expect(screen.getByText("Track 119")).toBeTruthy();
    tracks.unshift({ id: "t-new", title: "Track New", stream_url: "/stream/new" });
    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.filter(([input]) => new URL(String(input), "http://localhost").pathname === "/api/audio"),
      ).toHaveLength(2),
    );
    const audioCalls = fetchSpy.mock.calls.filter(
      ([input]) => new URL(String(input), "http://localhost").pathname === "/api/audio",
    );
    const secondUrl = new URL(String(audioCalls[1]?.[0]), "http://localhost");
    expect(secondUrl.searchParams.get("cursor")).toBe("a1");
    await waitFor(() => expect(screen.getByText("Track 120")).toBeTruthy());
    expect(screen.getAllByText("Track 119")).toHaveLength(1);
  });

  it("hides the search box on collections, whose endpoint has no query parameter", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 1 }];
    await renderLibrary("/library?lib=books&view=collections", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/collections") {
        return Promise.resolve(json([{ id: "c1", name: "Favourites", count: 1, covers: [] }]));
      }
      if (url.pathname === "/api/books") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Favourites")).toBeTruthy();
    expect(screen.queryByLabelText("Search this shelf")).toBeNull();
  });

  it("pages series with the server cursor so an inserted series does not duplicate the last row", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 121 }];
    const series = Array.from({ length: 121 }, (_, index) => ({
      library_id: "books",
      library_name: "Books",
      name: `Series ${index}`,
      count: 1,
      cover_url: "",
    }));
    const { fetchSpy } = await renderLibrary("/library?lib=books&view=series", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/series") {
        const limit = Number(url.searchParams.get("limit") ?? "120");
        const cursor = url.searchParams.get("cursor");
        const offset = Number(url.searchParams.get("offset") ?? "0");
        let start = offset;
        if (cursor === "c1") {
          const anchor = series.findIndex((row) => row.name === "Series 119");
          start = anchor + 1;
        }
        const rows = series.slice(start, start + limit);
        const headers: Record<string, string> = { "X-Total-Count": String(series.length) };
        if (cursor === null && rows.length > 0 && start + rows.length < series.length) {
          headers["X-Next-Cursor"] = "c1";
        }
        return Promise.resolve(json(rows, headers));
      }
      if (url.pathname === "/api/books") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Series 0")).toBeTruthy();
    expect(screen.getByText("Series 119")).toBeTruthy();
    series.unshift({
      library_id: "books",
      library_name: "Books",
      name: "Series New",
      count: 1,
      cover_url: "",
    });
    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.filter(([input]) => new URL(String(input), "http://localhost").pathname === "/api/series"),
      ).toHaveLength(2),
    );
    const seriesCalls = fetchSpy.mock.calls.filter(
      ([input]) => new URL(String(input), "http://localhost").pathname === "/api/series",
    );
    const secondUrl = new URL(String(seriesCalls[1]?.[0]), "http://localhost");
    expect(secondUrl.searchParams.get("cursor")).toBe("c1");
    await waitFor(() => expect(screen.getByText("Series 120")).toBeTruthy());
    expect(screen.getAllByText("Series 119")).toHaveLength(1);
  });

  it("keeps the loaded series and offers a retry when the next page cursor is stale", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 130 }];
    const series = Array.from({ length: 120 }, (_, index) => ({
      library_id: "books",
      library_name: "Books",
      name: `Series ${index}`,
      count: 1,
      cover_url: "",
    }));
    let seriesCalls = 0;
    await renderLibrary("/library?lib=books&view=series", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/series") {
        seriesCalls += 1;
        if (seriesCalls === 1) {
          return Promise.resolve(json(series, { "X-Total-Count": "130", "X-Next-Cursor": "c1" }));
        }
        return Promise.resolve(new Response("Series cursor expired; reload the index", { status: 409 }));
      }
      if (url.pathname === "/api/books") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Series 0")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    expect(await screen.findByText(/Couldn't refresh/)).toBeTruthy();
    expect(screen.getByText("Series 0")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
  });

  it("opens a Jellyfin catalog deep link with a back bar to the connection hub and no catalogue chips", async () => {
    const connectionId = "connection-0000000001";
    const moviesId = `jellyfin-srv:${connectionId}:view-movies`;
    const tvId = `jellyfin-srv:${connectionId}:view-tv`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      { id: moviesId, name: "Movies", kind: "movies", count: 3, jellyfin_connection_id: connectionId, jellyfin_connection_name: "AIOStreams" },
      { id: tvId, name: "TV", kind: "tv", count: 2, jellyfin_connection_id: connectionId, jellyfin_connection_name: "AIOStreams" },
    ];
    const { fetchSpy } = await renderLibrary(`/library?lib=${encodeURIComponent(moviesId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/videos" && url.searchParams.get("library") === moviesId) {
        return Promise.resolve(
          json(
            [{ id: "movie-1", title: "Dune", year: 2024, revision: "etag-movie-1", artwork_url: "" }],
            { "X-Total-Count": "1" },
          ),
        );
      }
      if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === tvId) {
        return Promise.resolve(
          json(
            [
              {
                name: "Foundation",
                source_name: "series-1",
                item_id: "series-1",
                count: 2,
                seasons: [{ number: 1, count: 2 }],
                artwork_url: "",
                year: 2021,
              },
            ],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    // Deep link to a view library opens that catalog. There are no catalogue chips or Movies/Shows toggle: the
    // page title carries the view name and a back bar leads to the connection hub.
    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "Movies" })).toBeTruthy();
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    expect(screen.queryByRole("tab", { name: "Shows" })).toBeNull();
    expect(screen.queryByRole("tab", { name: "In Progress" })).toBeNull();
    // Video shelves use the same underlined text tabs as every other shelf now.
    expect(screen.getByRole("tablist", { name: "Video filter" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: /Unwatched/ })).toBeTruthy();
    const back = screen.getByRole("button", { name: "Back to catalogs" });
    expect(back.querySelector("svg")).not.toBeNull();

    fireEvent.click(back);

    // Back lands on the sectioned hub, where one row per catalog opens its view.
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Movies" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Shows" })).toBeTruthy();
    const moviesRow = screen.getByRole("button", { name: "Movies" });
    const tvRow = screen.getByRole("button", { name: "TV" });
    expect(within(moviesRow).getByText("3")).toBeTruthy();
    expect(within(tvRow).getByText("2")).toBeTruthy();

    fireEvent.click(tvRow);

    expect(await screen.findByText("Foundation")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "TV" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Back to catalogs" })).toBeTruthy();
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/video-shows" && url.searchParams.get("library") === tvId;
        }),
      ).toBe(true),
    );

    // The phone's shelves picker opens the connection hub, not a catalog view.
    fireEvent.click(screen.getByRole("button", { name: "Switch shelf" }));
    const menuItems = screen.getAllByRole("menuitemradio");
    expect(menuItems.map((item) => item.textContent?.replace("✓", "").trim())).toEqual(["Books", "AIOStreams"]);
    expect(screen.getByRole("menuitemradio", { name: /AIOStreams/ }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("menuitemradio", { name: /AIOStreams/ }));
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
  });

  it("renders the connection hub with sections, rows, counts and pushes catalog history so Back returns", async () => {
    const connectionId = "connection-0000000004";
    const moviesId = `jellyfin-srv:${connectionId}:view-movies`;
    const tvId = `jellyfin-srv:${connectionId}:view-tv`;
    const torboxId = `jellyfin-srv:${connectionId}:view-torbox`;
    const favoriteId = `jellyfin-srv:${connectionId}:view-favorite`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      {
        id: moviesId,
        name: "Popular",
        kind: "movies",
        count: 3,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
      },
      {
        id: tvId,
        name: "Top Shows",
        kind: "tv",
        count: 2,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
      },
      {
        id: torboxId,
        name: "TorBox",
        kind: "tv",
        count: 4,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
        jellyfin_inferred_kind: true,
      },
      {
        id: favoriteId,
        name: "Favorite movies",
        kind: "movies",
        count: 9,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
        jellyfin_favorite: true,
      },
    ];
    const { router } = await renderLibrary(`/library?conn=${encodeURIComponent(connectionId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/videos" && url.searchParams.get("library") === moviesId) {
        return Promise.resolve(
          json(
            [{ id: "movie-1", title: "Dune", year: 2024, revision: "etag-movie-1", artwork_url: "" }],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.queryByRole("tablist")).toBeNull();
    // Sections in fixed order; empty ones are not drawn.
    expect(screen.getAllByRole("heading", { level: 2 }).map((heading) => heading.textContent)).toEqual([
      "Favorites",
      "Movies",
      "Shows",
      "Files",
    ]);

    const favoriteRow = screen.getByRole("button", { name: "Favorite movies" });
    expect(within(favoriteRow).getByText("9")).toBeTruthy();
    const moviesRow = screen.getByRole("button", { name: "Popular" });
    expect(within(moviesRow).getByText("3")).toBeTruthy();
    expect(moviesRow.tagName).toBe("BUTTON");
    expect(moviesRow.getAttribute("tabindex")).toBeNull();
    expect(moviesRow.querySelector("svg")).not.toBeNull();
    const showsRow = screen.getByRole("button", { name: "Top Shows" });
    expect(within(showsRow).getByText("2")).toBeTruthy();
    const filesRow = screen.getByRole("button", { name: "TorBox" });
    expect(within(filesRow).getByText("4")).toBeTruthy();
    // A favorite virtual catalog is not repeated under Movies.
    expect(screen.getByRole("button", { name: "Popular" })).toBeTruthy();

    fireEvent.click(moviesRow);

    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "Popular Movies" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Back to catalogs" })).toBeTruthy();

    // Opening a catalog pushed history, so the browser's own Back returns to the hub.
    router.history.back();
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Popular" })).toBeTruthy();
  });

  it("opens Favorite movies and Favorite shows from the hub with counts, back bar and the Unwatched filter", async () => {
    const connectionId = "connection-0000000005";
    const favoriteMoviesId = `jellyfin-srv:${connectionId}:favorites-movies`;
    const favoriteShowsId = `jellyfin-srv:${connectionId}:favorites-shows`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      {
        id: favoriteMoviesId,
        name: "Favorite movies",
        kind: "movies",
        count: 1,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
        jellyfin_favorite: true,
      },
      {
        id: favoriteShowsId,
        name: "Favorite shows",
        kind: "tv",
        count: 8,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
        jellyfin_favorite: true,
      },
    ];
    const { fetchSpy } = await renderLibrary(`/library?conn=${encodeURIComponent(connectionId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/videos" && url.searchParams.get("library") === favoriteMoviesId) {
        if (url.searchParams.get("limit") === "1") return Promise.resolve(json([], { "X-Total-Count": "1" }));
        return Promise.resolve(
          json([{ id: "movie-1", title: "Dune", year: 2024, revision: "etag-movie-1", artwork_url: "" }], {
            "X-Total-Count": "1",
          }),
        );
      }
      if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === favoriteShowsId) {
        if (url.searchParams.get("limit") === "1") return Promise.resolve(json([], { "X-Total-Count": "8" }));
        return Promise.resolve(
          json(
            [
              {
                name: "Foundation",
                source_name: "series-1",
                item_id: "series-1",
                count: 8,
                seasons: [],
                artwork_url: "/api/video-artwork/favorite/foundation",
                year: 2021,
              },
            ],
            { "X-Total-Count": "8" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Favorites" })).toBeTruthy();
    const favoriteMoviesRow = screen.getByRole("button", { name: "Favorite movies" });
    const favoriteShowsRow = screen.getByRole("button", { name: "Favorite shows" });
    expect(within(favoriteMoviesRow).getByText("1")).toBeTruthy();
    expect(within(favoriteShowsRow).getByText("8")).toBeTruthy();
    // Virtual favorite catalogs stay in Favorites and do not repeat under Movies/Shows.
    expect(screen.queryByRole("heading", { level: 2, name: "Movies" })).toBeNull();
    expect(screen.queryByRole("heading", { level: 2, name: "Shows" })).toBeNull();

    fireEvent.click(favoriteMoviesRow);
    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "Favorite movies" })).toBeTruthy();
    const back = screen.getByRole("button", { name: "Back to catalogs" });
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/videos" && url.searchParams.get("library") === favoriteMoviesId;
        }),
      ).toBe(true),
    );
    const movieFilter = screen.getByRole("tablist", { name: "Video filter" });
    fireEvent.click(within(movieFilter).getByRole("tab", { name: /Unwatched/ }));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return (
            url.pathname === "/api/videos" &&
            url.searchParams.get("library") === favoriteMoviesId &&
            url.searchParams.get("played") === "unplayed"
          );
        }),
      ).toBe(true),
    );

    fireEvent.click(back);
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Favorite shows" }));
    expect(await screen.findByText("Foundation")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "Favorite shows" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Back to catalogs" })).toBeTruthy();
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/video-shows" && url.searchParams.get("library") === favoriteShowsId;
        }),
      ).toBe(true),
    );
    const showFilter = screen.getByRole("tablist", { name: "Video filter" });
    fireEvent.click(within(showFilter).getByRole("tab", { name: /Unwatched/ }));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return (
            url.pathname === "/api/video-shows" &&
            url.searchParams.get("library") === favoriteShowsId &&
            url.searchParams.get("played") === "unplayed"
          );
        }),
      ).toBe(true),
    );
  });

  it("renders every catalogue of a mixed connection as a row instead of a chip wall", async () => {
    const connectionId = "connection-0000000002";
    const baseNames = [
      "Popular",
      "Year",
      "Language",
      "Trending",
      "Netflix",
      "HBO Max",
      "Disney+",
      "Prime Video",
      "Apple TV+",
      "Top 10",
    ];
    const viewId = (slug: string, kind: string) => `jellyfin-srv:${connectionId}:${slug}-${kind}`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      ...baseNames.flatMap((name, index) => {
        const slug = `view-${index}`;
        return [
          {
            id: viewId(slug, "movies"),
            name,
            kind: "movies",
            count: 3,
            jellyfin_connection_id: connectionId,
            jellyfin_connection_name: "AIOStreams",
          },
          {
            id: viewId(slug, "tv"),
            name,
            kind: "tv",
            count: 2,
            jellyfin_connection_id: connectionId,
            jellyfin_connection_name: "AIOStreams",
          },
        ];
      }),
    ];
    await renderLibrary(`/library?conn=${encodeURIComponent(connectionId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(screen.getAllByRole("heading", { level: 2 }).map((heading) => heading.textContent)).toEqual(["Movies", "Shows"]);
    const rows = screen.getAllByRole("button").filter((button) => button.getAttribute("aria-label") !== "Switch shelf");
    expect(rows).toHaveLength(20);
    // Every base name appears once under Movies and once under Shows, in server order.
    expect(rows.slice(0, 10).map((row) => row.textContent)).toEqual(baseNames.map((name) => `${name}3`));
    expect(rows.slice(10).map((row) => row.textContent)).toEqual(baseNames.map((name) => `${name}2`));
  });

  it("omits empty hub sections for a single-kind Jellyfin connection", async () => {
    const connectionId = "connection-0000000003";
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      {
        id: `jellyfin-srv:${connectionId}:popular-movies`,
        name: "Popular",
        kind: "movies",
        count: 3,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
      },
      {
        id: `jellyfin-srv:${connectionId}:year-movies`,
        name: "Year",
        kind: "movies",
        count: 2,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
      },
    ];
    await renderLibrary(`/library?conn=${encodeURIComponent(connectionId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 2 }).map((heading) => heading.textContent)).toEqual(["Movies"]);
    expect(screen.queryByRole("heading", { level: 2, name: "Shows" })).toBeNull();
    expect(screen.queryByRole("heading", { level: 2, name: "Files" })).toBeNull();
    expect(screen.queryByRole("heading", { level: 2, name: "Favorites" })).toBeNull();
    expect(
      screen
        .getAllByRole("button")
        .filter((button) => button.getAttribute("aria-label") !== "Switch shelf")
        .map((row) => row.textContent),
    ).toEqual(["Popular3", "Year2"]);
  });

  it("labels a local video shelf with its type but does not duplicate a name that already says it", async () => {
    const libraries = [
      { id: "popular-movies", name: "Popular", kind: "movies", count: 1 },
      { id: "movies", name: "Movies", kind: "movies", count: 1 },
    ];
    await renderLibrary("/library?lib=popular-movies", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/videos") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText(/No titles in this shelf yet/)).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Popular Movies");
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();

    cleanup();
    await renderLibrary("/library?lib=movies", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/videos") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText(/No titles in this shelf yet/)).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Movies");
  });

  it("renders a plain library without a Jellyfin connection heading or sub-shelf chips", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 1 }];
    await renderLibrary("/library?lib=books", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/books") {
        return Promise.resolve(
          json(
            [
              {
                id: "b1",
                library_id: "books",
                library_name: "Books",
                library_kind: "books",
                title: "Dune",
                authors: ["Frank Herbert"],
                format: "epub",
                cover_url: "",
                read_url: "/read",
                download_url: "/download",
              },
            ],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "Books" })).toBeTruthy();
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    expect(screen.queryByRole("button", { name: "Back to catalogs" })).toBeNull();
    expect(screen.getByRole("tab", { name: /All/ })).toBeTruthy();
    expect(screen.getByRole("tab", { name: /Unread/ })).toBeTruthy();
    expect(screen.queryByRole("tab", { name: /Unwatched/ })).toBeNull();
    expect(screen.queryByRole("tab", { name: "AIOStreams" })).toBeNull();
  });

  it("shows All | Unwatched on a video shelf, counts from server totals and filters through played", async () => {
    const libraries = [{ id: "movies", name: "Movies", kind: "movies", count: 3 }];
    const allMovies = [
      { id: "m1", title: "Dune", year: 2021, revision: "r1", artwork_url: "" },
      { id: "m2", title: "Arrival", year: 2016, revision: "r2", artwork_url: "" },
    ];
    const unwatchedMovies = [{ id: "m2", title: "Arrival", year: 2016, revision: "r2", artwork_url: "" }];
    const { fetchSpy } = await renderLibrary("/library?lib=movies", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/videos") {
        const played = url.searchParams.get("played");
        const limit = url.searchParams.get("limit") ?? "120";
        const rows = played === "unplayed" ? unwatchedMovies : allMovies;
        const total = played === "unplayed" ? 2 : 3;
        if (limit === "1") return Promise.resolve(json([], { "X-Total-Count": String(total) }));
        return Promise.resolve(json(rows, { "X-Total-Count": String(total) }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.getByText("Arrival")).toBeTruthy();
    expect(screen.getByRole("tab", { name: /All/ })).toBeTruthy();
    const group = screen.getByRole("tablist", { name: "Video filter" });
    const allOption = within(group).getByRole("tab", { name: /All/ });
    const unwatchedOption = within(group).getByRole("tab", { name: /Unwatched/ });
    expect(screen.queryByRole("tab", { name: /In Progress/ })).toBeNull();
    expect(screen.queryByRole("tab", { name: /Unread/ })).toBeNull();
    expect(allOption.getAttribute("aria-selected")).toBe("true");
    expect(unwatchedOption.getAttribute("aria-selected")).toBe("false");
    await waitFor(() => expect(allOption.querySelector("span")?.textContent).toBe("3"));
    await waitFor(() => expect(unwatchedOption.querySelector("span")?.textContent).toBe("2"));

    fireEvent.click(unwatchedOption);

    await waitFor(() => expect(unwatchedOption.getAttribute("aria-selected")).toBe("true"));
    expect(allOption.getAttribute("aria-selected")).toBe("false");
    await waitFor(() => expect(screen.queryByText("Dune")).toBeNull());
    expect(screen.getByText("Arrival")).toBeTruthy();
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return (
            url.pathname === "/api/videos" &&
            url.searchParams.get("played") === "unplayed" &&
            url.searchParams.get("limit") === "120" &&
            url.searchParams.get("offset") === "0"
          );
        }),
      ).toBe(true),
    );
  });

  it("shows All | Unwatched on a Jellyfin video view and filters video-shows through played", async () => {
    const connectionId = "connection-0000000001";
    const tvId = `jellyfin-srv:${connectionId}:view-tv`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 1 },
      {
        id: tvId,
        name: "Popular",
        kind: "tv",
        count: 5,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
      },
    ];
    const allShows = [
      { name: "Seen Show", source_name: "s1", item_id: "s1", count: 2, seasons: [{ number: 1, count: 2 }], artwork_url: "" },
      { name: "Loose Show", source_name: "s2", item_id: "s2", count: 3, seasons: [{ number: 1, count: 3 }], artwork_url: "" },
    ];
    const unwatchedShows = [{ name: "Loose Show", source_name: "s2", item_id: "s2", count: 3, seasons: [{ number: 1, count: 3 }], artwork_url: "" }];
    const { fetchSpy } = await renderLibrary(`/library?lib=${encodeURIComponent(tvId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === tvId) {
        const played = url.searchParams.get("played");
        const limit = url.searchParams.get("limit") ?? "120";
        const rows = played === "unplayed" ? unwatchedShows : allShows;
        const total = played === "unplayed" ? 2 : 5;
        if (limit === "1") return Promise.resolve(json([], { "X-Total-Count": String(total) }));
        return Promise.resolve(json(rows, { "X-Total-Count": String(total) }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Seen Show")).toBeTruthy();
    expect(screen.getByText("Loose Show")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Back to catalogs" })).toBeTruthy();
    const group = screen.getByRole("tablist", { name: "Video filter" });
    const allOption = within(group).getByRole("tab", { name: /All/ });
    const unwatchedOption = within(group).getByRole("tab", { name: /Unwatched/ });
    await waitFor(() => expect(allOption.querySelector("span")?.textContent).toBe("5"));
    await waitFor(() => expect(unwatchedOption.querySelector("span")?.textContent).toBe("2"));

    fireEvent.click(unwatchedOption);

    await waitFor(() => expect(unwatchedOption.getAttribute("aria-selected")).toBe("true"));
    await waitFor(() => expect(screen.queryByText("Seen Show")).toBeNull());
    expect(screen.getByText("Loose Show")).toBeTruthy();
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return (
            url.pathname === "/api/video-shows" &&
            url.searchParams.get("library") === tvId &&
            url.searchParams.get("played") === "unplayed" &&
            url.searchParams.get("limit") === "120" &&
            url.searchParams.get("offset") === "0"
          );
        }),
      ).toBe(true),
    );
  });

  it("clears the status filter when switching shelves so Unplayed never becomes Unwatched", async () => {
    const libraries = [
      { id: "podcasts", name: "Podcasts", kind: "podcasts", count: 1 },
      { id: "movies", name: "Movies", kind: "movies", count: 1 },
    ];
    const { fetchSpy, router } = await renderLibrary("/library?lib=podcasts&status=unplayed", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/audio" || url.pathname === "/api/videos") {
        return Promise.resolve(json([], { "X-Total-Count": "0" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const unplayed = await screen.findByRole("tab", { name: /Unplayed/ });
    expect(unplayed.getAttribute("aria-selected")).toBe("true");

    fireEvent.click(screen.getByRole("button", { name: "Switch shelf" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: /Movies/ }));

    expect(await screen.findByRole("heading", { level: 1, name: "Movies" })).toBeTruthy();
    await waitFor(() => {
      expect((router.state.location.search as { status?: string }).status).toBeUndefined();
    });
    expect(
      fetchSpy.mock.calls.some(([input]) => {
        const url = new URL(String(input), "http://localhost");
        return (
          url.pathname === "/api/videos" &&
          url.searchParams.get("played") === "unplayed" &&
          url.searchParams.get("limit") === "120"
        );
      }),
    ).toBe(false);
    const all = screen.getByRole("tab", { name: "All" });
    expect(all.getAttribute("aria-selected")).toBe("true");
  });

  it("labels an inferred-kind Jellyfin view as Files and renders filename cards", async () => {
    const connectionId = "connection-0000000001";
    const torboxId = `jellyfin-srv:${connectionId}:view-torbox`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      {
        id: torboxId,
        name: "TorBox",
        kind: "tv",
        count: 1,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
        jellyfin_inferred_kind: true,
      },
    ];
    await renderLibrary(`/library?lib=${encodeURIComponent(torboxId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === torboxId) {
        return Promise.resolve(
          json(
            [
              {
                name: "Some.Release.S01E01.1080p.WEB-DL",
                source_name: "file-1",
                item_id: "file-1",
                count: 1,
                seasons: [],
                artwork_url: "",
                year: 2024,
              },
            ],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const heading = await screen.findByRole("heading", { level: 1, name: "TorBox Files" });
    expect(heading.textContent).toBe("TorBox Files");
    const card = screen.getByRole("link", { name: /Some\.Release\.S01E01\.1080p\.WEB-DL/ });
    expect(card.getAttribute("href")).toBe(`/library/show/${encodeURIComponent(torboxId)}/file-1`);
    expect(card.querySelector("img")).toBeNull();
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.queryByRole("button", { name: /Some\.Release\.S01E01/ })).toBeNull();
  });

  it("keeps Shows and artwork cards for a typed Jellyfin tv view", async () => {
    const connectionId = "connection-0000000001";
    const tvId = `jellyfin-srv:${connectionId}:view-tv`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 2 },
      {
        id: tvId,
        name: "Popular",
        kind: "tv",
        count: 1,
        jellyfin_connection_id: connectionId,
        jellyfin_connection_name: "AIOStreams",
      },
    ];
    await renderLibrary(`/library?lib=${encodeURIComponent(tvId)}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/video-shows" && url.searchParams.get("library") === tvId) {
        return Promise.resolve(
          json(
            [
              {
                name: "Foundation",
                source_name: "series-1",
                item_id: "series-1",
                count: 2,
                seasons: [{ number: 1, count: 2 }],
                artwork_url: "/api/video-artwork/example/foundation",
                year: 2021,
              },
            ],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const heading = await screen.findByRole("heading", { level: 1, name: "Popular Shows" });
    expect(heading.textContent).toBe("Popular Shows");
    expect(within(heading).getByText("Shows")).toBeTruthy();
    const card = screen.getByRole("button", { name: /Foundation/ });
    expect(card.querySelector("img")?.getAttribute("src")).toBe("/api/video-artwork/example/foundation");
    expect(screen.queryByRole("link", { name: /Foundation/ })).toBeNull();
  });

  it("opens phone search as a full-width field, keeps the typed text and closes with Escape", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 1 }];
    const { fetchSpy } = await renderLibrary("/library?lib=books", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/books") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "Books" })).toBeTruthy();
    expect(screen.queryByRole("searchbox", { name: "Search this shelf" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Search this shelf" }));
    const field = screen.getByRole("searchbox", { name: "Search this shelf" }) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "dune" } });
    expect(field.value).toBe("dune");

    fireEvent.keyDown(field, { key: "Escape" });
    expect(screen.queryByRole("searchbox", { name: "Search this shelf" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Search this shelf" }));
    expect((screen.getByRole("searchbox", { name: "Search this shelf" }) as HTMLInputElement).value).toBe("dune");
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/books" && url.searchParams.get("q") === "dune";
        }),
      ).toBe(true),
    );
  });

  it("reaches every shelf from the title chevron on a phone", async () => {
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 1 },
      { id: "podcasts", name: "Podcasts", kind: "podcasts", count: 1 },
      { id: "movies", name: "Movies", kind: "movies", count: 1 },
    ];
    const { router } = await renderLibrary("/library?lib=books", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/books" || url.pathname === "/api/audio" || url.pathname === "/api/videos") {
        return Promise.resolve(json([], { "X-Total-Count": "0" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "Books" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Switch shelf" }));
    expect(screen.getAllByRole("menuitemradio").map((item) => item.textContent?.trim())).toEqual([
      "Books",
      "Podcasts",
      "Movies",
    ]);
    fireEvent.click(screen.getByRole("menuitemradio", { name: /Podcasts/ }));
    expect(await screen.findByRole("heading", { level: 1, name: "Podcasts" })).toBeTruthy();
    await waitFor(() => expect((router.state.location.search as { lib?: string }).lib).toBe("podcasts"));
  });

  it("filters books through the same text tabs and keeps the status in the URL", async () => {
    const libraries = [{ id: "books", name: "Books", kind: "books", count: 3 }];
    const { fetchSpy, router } = await renderLibrary("/library?lib=books", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/books") {
        const status = url.searchParams.get("status");
        const limit = url.searchParams.get("limit") ?? "120";
        const rows = status === "unread"
          ? [{ id: "b2", library_id: "books", library_name: "Books", library_kind: "books", title: "Unread One", authors: ["A"], format: "epub", cover_url: "" }]
          : [
              { id: "b1", library_id: "books", library_name: "Books", library_kind: "books", title: "Read One", authors: ["A"], format: "epub", cover_url: "" },
              { id: "b2", library_id: "books", library_name: "Books", library_kind: "books", title: "Unread One", authors: ["A"], format: "epub", cover_url: "" },
            ];
        const total = limit === "1" ? (status === "unread" ? "1" : "2") : String(rows.length);
        return Promise.resolve(json(limit === "1" ? [] : rows, { "X-Total-Count": total }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Read One")).toBeTruthy();
    const tabs = screen.getByRole("tablist", { name: "Book filter" });
    const all = within(tabs).getByRole("tab", { name: /All/ });
    const unread = within(tabs).getByRole("tab", { name: /Unread/ });
    expect(all.getAttribute("aria-selected")).toBe("true");
    await waitFor(() => expect(unread.querySelector("span")?.textContent).toBe("1"));
    fireEvent.click(unread);
    expect(await screen.findByText("Unread One")).toBeTruthy();
    await waitFor(() => expect((router.state.location.search as { status?: string }).status).toBe("unread"));
    await waitFor(() =>
      expect(
        fetchSpy.mock.calls.some(([input]) => {
          const url = new URL(String(input), "http://localhost");
          return url.pathname === "/api/books" && url.searchParams.get("status") === "unread";
        }),
      ).toBe(true),
    );
  });

  it("keeps Playlists reachable from the music shelf's sort and view menu", async () => {
    const libraries = [{ id: "music", name: "Music", kind: "music", count: 1 }];
    await renderLibrary("/library?lib=music", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/audio") return Promise.resolve(json([], { "X-Total-Count": "0" }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "Music" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sort and view" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: /Playlists/ }));
    expect(await screen.findByText("Playlists screen")).toBeTruthy();
  });
});
