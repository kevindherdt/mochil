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
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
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
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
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
  return { fetchSpy, client };
}

function movieFetch(libraryId: string, favorite: boolean, favoriteError?: { status: number; body: unknown }) {
  let favoriteState = favorite;
  return (input: RequestInfo | URL, init?: RequestInit) => {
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
              favorite: favoriteState,
              artwork_url: `/api/video-artwork/${libraryId}/movie-1`,
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    }
    if (url.pathname === "/api/video-favorite") {
      if (favoriteError !== undefined) {
        return Promise.resolve(
          new Response(JSON.stringify(favoriteError.body), {
            status: favoriteError.status,
            headers: { "Content-Type": "application/json" },
          }),
        );
      }
      const request = JSON.parse(String(init?.body)) as { library: string; item: string };
      favoriteState = init?.method === "POST";
      return Promise.resolve(json({ favorite: favoriteState, ...request }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

function showFetch(libraryId: string, favorite: boolean) {
  let favoriteState = favorite;
  return (input: RequestInfo | URL, init?: RequestInit) => {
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
              favorite: favoriteState,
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
    if (url.pathname === "/api/video-favorite") {
      favoriteState = init?.method === "POST";
      return Promise.resolve(json({ favorite: favoriteState }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

function favoriteCalls(fetchSpy: ReturnType<typeof vi.fn>) {
  return fetchSpy.mock.calls
    .map(([input, init]) => ({
      url: new URL(String(input), "http://localhost"),
      init: (init ?? {}) as RequestInit,
    }))
    .filter((call) => call.url.pathname === "/api/video-favorite");
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Jellyfin favorite toggle", () => {
  it("shows a Jellyfin movie's favorite state, writes DELETE/POST, updates the UI and invalidates library queries", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-movies";
    const { fetchSpy, client } = await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch(libraryId, true),
    );
    const invalidateSpy = vi.spyOn(client, "invalidateQueries");
    client.setQueryData(["library", "libraries"], []);

    expect(await screen.findByText("Dune")).toBeTruthy();
    const remove = await screen.findByRole("button", { name: "Remove from favorites" });
    expect(remove.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(remove);

    const add = await screen.findByRole("button", { name: "Add to favorites" });
    expect(add.getAttribute("aria-pressed")).toBe("false");
    let calls = favoriteCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.init.method).toBe("DELETE");
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ library: libraryId, item: "movie-1" });
    await waitFor(() => expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["library"] }));

    fireEvent.click(add);
    expect(await screen.findByRole("button", { name: "Remove from favorites" })).toBeTruthy();
    calls = favoriteCalls(fetchSpy);
    expect(calls).toHaveLength(2);
    expect(calls[1]?.init.method).toBe("POST");
    expect(JSON.parse(String(calls[1]?.init.body))).toEqual({ library: libraryId, item: "movie-1" });
  });

  it("does not show the favorite toggle on a local movie", async () => {
    await renderAt(
      "/library/video/movies/movie-1",
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch("movies", false),
    );
    expect(await screen.findByText("Dune")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add to favorites" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Remove from favorites" })).toBeNull();
  });

  it("shows a Jellyfin show's favorite state and writes its series id", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-tv";
    const { fetchSpy } = await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch(libraryId, true),
    );
    expect(await screen.findByText("Foundation")).toBeTruthy();
    const remove = await screen.findByRole("button", { name: "Remove from favorites" });
    expect(remove.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(remove);

    const add = await screen.findByRole("button", { name: "Add to favorites" });
    expect(add.getAttribute("aria-pressed")).toBe("false");
    const calls = favoriteCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.init.method).toBe("DELETE");
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ library: libraryId, item: "series-1" });
  });

  it("does not show the favorite toggle on a local show", async () => {
    await renderAt(
      "/library/show/tv/series-1",
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch("tv", false),
    );
    expect(await screen.findByText("Foundation")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add to favorites" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Remove from favorites" })).toBeNull();
  });

  it("keeps the new state while refetching, then lets the refetched server value win", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-movies";
    let videoCalls = 0;
    let release: (() => void) | undefined;
    const listBody = () =>
      JSON.stringify([
        {
          id: "movie-1",
          title: "Dune",
          year: 2024,
          revision: "etag-movie-1",
          favorite: true,
          artwork_url: `/api/video-artwork/${libraryId}/movie-1`,
        },
      ]);
    const listResponse = () =>
      new Response(listBody(), {
        status: 200,
        headers: { "Content-Type": "application/json", "X-Total-Count": "1" },
      });
    await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      (input, init) => {
        const url = new URL(String(input), "http://localhost");
        if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
          videoCalls += 1;
          if (videoCalls === 1) return Promise.resolve(listResponse());
          return new Promise<Response>((resolve) => {
            release = () => resolve(listResponse());
          });
        }
        if (url.pathname === "/api/video-favorite") {
          return Promise.resolve(json({ favorite: init?.method === "POST" ? true : false }));
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      },
    );

    expect(await screen.findByRole("button", { name: "Remove from favorites" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Remove from favorites" }));

    // While the server is reloading, the button shows the mutation's answer, not a flicker back to true.
    expect(await screen.findByRole("button", { name: "Add to favorites" })).toBeTruthy();
    await waitFor(() => expect(release).toBeDefined());
    expect(screen.getByRole("button", { name: "Add to favorites" }).getAttribute("aria-pressed")).toBe("false");

    act(() => release?.());

    // The refetched list still says favorite=true, so the server's value replaces the mutation's answer.
    expect(await screen.findByRole("button", { name: "Remove from favorites" })).toBeTruthy();
  });

  it("surfaces a favorite write error inline and keeps the previous state", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-movies";
    await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch(libraryId, false, {
        status: 502,
        body: { code: "jellyfin_reauth", error: "Jellyfin sign-in expired — sign in again in Settings" },
      }),
    );
    const add = await screen.findByRole("button", { name: "Add to favorites" });
    expect(add.getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(add);
    expect(await screen.findByText("Jellyfin sign-in expired — sign in again in Settings")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Add to favorites" }).getAttribute("aria-pressed")).toBe("false");
  });
});
