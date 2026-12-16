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
  const router = createRouter({
    routeTree: root.addChildren([library]),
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
  return { fetchSpy };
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
    const retry = screen.getByRole("button", { name: "Try again" });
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
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  });
});
