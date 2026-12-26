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
import type {} from "../../src/app/router";
import { HeaderSlotContext } from "../../src/shell/headerSlot";
import { PlayerProvider } from "../../src/features/player/PlayerContext";
import { LibraryScreen } from "../../src/features/library/screens/LibraryScreen";
import { PlaylistsScreen, PlaylistScreen } from "../../src/features/library/screens/PlaylistsScreen";

function LibraryWithHeader() {
  const [slot, setSlot] = useState<HTMLDivElement | null>(null);
  return (
    <HeaderSlotContext.Provider value={slot}>
      <div ref={setSlot} />
      <LibraryScreen />
    </HeaderSlotContext.Provider>
  );
}

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

async function renderRoutes(
  initialEntry: string,
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryWithHeader });
  const playlists = createRoute({ getParentRoute: () => root, path: "/playlists", component: PlaylistsScreen });
  const playlist = createRoute({ getParentRoute: () => root, path: "/playlists/$name", component: PlaylistScreen });
  const router = createRouter({
    routeTree: root.addChildren([library, playlists, playlist]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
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

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.localStorage.clear();
});

function jellyfinFetch(connectionId: string, moviesId: string) {
  const libraries = [
    { id: "books", name: "Books", kind: "books", count: 2 },
    {
      id: moviesId,
      name: "Popular",
      kind: "movies",
      count: 1,
      jellyfin_connection_id: connectionId,
      jellyfin_connection_name: "AIOStreams",
    },
  ];
  return (input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === moviesId) {
      return Promise.resolve(
        json(
          [{ id: "movie-1", title: "Dune", year: 2024, revision: "r1", artwork_url: "" }],
          { "X-Total-Count": "1" },
        ),
      );
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

describe("going up without adding history entries", () => {
  it("Back to catalogs returns up from an in-app catalog so browser Back does not reopen it", async () => {
    const connectionId = "connection-0000000001";
    const moviesId = `jellyfin-srv:${connectionId}:view-movies`;
    const { router } = await renderRoutes(`/library?conn=${connectionId}`, jellyfinFetch(connectionId, moviesId));

    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Popular/ }));
    expect(await screen.findByText("Dune")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Back to catalogs" }));
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();

    router.history.back();
    await waitFor(() => {
      expect((router.state.location.search as { lib?: string }).lib).toBeUndefined();
    });
    expect(screen.getByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.queryByText("Dune")).toBeNull();
  });

  it("Back to catalogs works from a direct link without leaving the catalog in browser history", async () => {
    const connectionId = "connection-0000000001";
    const moviesId = `jellyfin-srv:${connectionId}:view-movies`;
    const { router } = await renderRoutes(
      `/library?lib=${encodeURIComponent(moviesId)}`,
      jellyfinFetch(connectionId, moviesId),
    );

    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Back to catalogs" }));
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();

    router.history.back();
    await waitFor(() => {
      expect((router.state.location.search as { lib?: string }).lib).toBeUndefined();
    });
    expect(screen.getByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.queryByText("Dune")).toBeNull();
  });

  it("All playlists returns up from an in-app playlist so browser Back does not reopen it", async () => {
    const playlist = {
      name: "Night drive",
      items: [
        {
          id: "t1",
          library_id: "music",
          title: "First",
          artist: "A",
          album: "X",
          artwork_url: "",
          stream_url: "/s1",
        },
      ],
    };
    const { router } = await renderRoutes("/playlists", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/audio-playlists") return Promise.resolve(json([playlist], { ETag: "rev-1" }));
      if (url.pathname === `/api/audio-playlists/${encodeURIComponent("Night drive")}`) {
        return Promise.resolve(json(playlist, { ETag: "rev-1" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { level: 1, name: "Playlists" })).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: /Night drive/ }));
    expect(await screen.findByRole("button", { name: "Play all tracks" })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /all playlists/i }));
    expect(await screen.findByRole("heading", { level: 1, name: "Playlists" })).toBeTruthy();

    router.history.back();
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/playlists");
    });
    expect(screen.getByRole("heading", { level: 1, name: "Playlists" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Play all tracks" })).toBeNull();
  });

  it("All playlists works from a direct link without leaving the detail page in browser history", async () => {
    const playlist = {
      name: "Night drive",
      items: [
        {
          id: "t1",
          library_id: "music",
          title: "First",
          artist: "A",
          album: "X",
          artwork_url: "",
          stream_url: "/s1",
        },
      ],
    };
    const { router } = await renderRoutes(`/playlists/${encodeURIComponent("Night drive")}`, (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/audio-playlists") return Promise.resolve(json([playlist], { ETag: "rev-1" }));
      if (url.pathname === `/api/audio-playlists/${encodeURIComponent("Night drive")}`) {
        return Promise.resolve(json(playlist, { ETag: "rev-1" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("button", { name: "Play all tracks" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /all playlists/i }));
    expect(await screen.findByRole("heading", { level: 1, name: "Playlists" })).toBeTruthy();

    router.history.back();
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/playlists");
    });
    expect(screen.getByRole("heading", { level: 1, name: "Playlists" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Play all tracks" })).toBeNull();
  });
});
