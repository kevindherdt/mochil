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

function errorJson(status: number, error: string) {
  return new Response(JSON.stringify({ error }), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

async function renderAt(
  initialEntry: string,
  path: string,
  component: () => React.ReactElement,
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
  extraRoutes: { path: string; component: () => React.ReactElement }[] = [],
) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const route = createRoute({ getParentRoute: () => root, path, component });
  const children = [route, ...extraRoutes.map((item) =>
    createRoute({ getParentRoute: () => root, path: item.path, component: item.component }),
  )];
  const router = createRouter({
    routeTree: root.addChildren(children),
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

interface MovieOptions {
  progress?: { position_seconds: number; duration_seconds: number; finished?: boolean };
  patch?: () => Promise<Response>;
}

interface MutableProgress {
  position_seconds: number;
  duration_seconds: number;
  finished?: boolean | undefined;
}

function movieFetch(libraryId: string, options: MovieOptions = {}) {
  let progress: MutableProgress | undefined = options.progress;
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
              artwork_url: `/api/video-artwork/${libraryId}/movie-1`,
              ...(progress === undefined ? {} : { progress }),
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    }
    if (url.pathname === "/api/video-progress/" + encodeURIComponent(libraryId) + "/movie-1") {
      if (init?.method !== "PATCH") return Promise.resolve(new Response("method not allowed", { status: 405 }));
      if (options.patch !== undefined) return options.patch();
      const body = JSON.parse(String(init.body)) as { finished: boolean };
      const duration = progress?.duration_seconds ?? 100;
      progress = body.finished
        ? { position_seconds: duration, duration_seconds: duration, finished: true }
        : {
            position_seconds: 0,
            duration_seconds: duration,
            ...(libraryId.startsWith("jellyfin-srv:") ? { finished: false } : {}),
          };
      return Promise.resolve(json(progress));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

function patchCalls(fetchSpy: ReturnType<typeof vi.fn>) {
  return fetchSpy.mock.calls
    .map(([input, init]) => ({
      url: new URL(String(input), "http://localhost"),
      init: (init ?? {}) as RequestInit,
    }))
    .filter((call) => call.init.method === "PATCH");
}

function mutableMovieFetch(
  libraryId: string,
  server: { progress: MutableProgress; jellyfin: boolean },
) {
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
              artwork_url: `/api/video-artwork/${libraryId}/movie-1`,
              progress: server.progress,
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    }
    if (url.pathname === `/api/video-progress/${encodeURIComponent(libraryId)}/movie-1`) {
      if (init?.method !== "PATCH") return Promise.resolve(new Response("method not allowed", { status: 405 }));
      const body = JSON.parse(String(init.body)) as { finished: boolean };
      const duration = server.progress.duration_seconds;
      // Mirrors the server: watched jumps to the end; un-watched resets the
      // position so the 95% rule reads unfinished again (local omits the field).
      server.progress = body.finished
        ? { position_seconds: duration, duration_seconds: duration, finished: true }
        : {
            position_seconds: 0,
            duration_seconds: duration,
            ...(server.jellyfin ? { finished: false } : {}),
          };
      return Promise.resolve(json(server.progress));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

function mutableEpisodeShowFetch(libraryId: string, server: { episodeProgress: MutableProgress }) {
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
              count: 1,
              seasons: [{ number: 1, count: 1 }],
              artwork_url: `/api/video-artwork/${libraryId}/series-1`,
              year: 2021,
            },
          ],
          { "X-Total-Count": "1" },
        ),
      );
    }
    if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
      if (url.searchParams.get("show") === "series-1") {
        return Promise.resolve(
          json(
            [
              {
                id: "ep-1",
                title: "Pilot",
                episode: 1,
                artwork_url: `/api/video-artwork/${libraryId}/ep-1`,
                progress: server.episodeProgress,
              },
            ],
            { "X-Total-Count": "1" },
          ),
        );
      }
      return Promise.resolve(json([], { "X-Total-Count": "0" }));
    }
    if (url.pathname === `/api/video-progress/${encodeURIComponent(libraryId)}/ep-1`) {
      if (init?.method !== "PATCH") return Promise.resolve(new Response("method not allowed", { status: 405 }));
      const body = JSON.parse(String(init.body)) as { finished: boolean };
      const duration = server.episodeProgress.duration_seconds;
      server.episodeProgress = body.finished
        ? { position_seconds: duration, duration_seconds: duration, finished: true }
        : { position_seconds: 0, duration_seconds: duration, finished: false };
      return Promise.resolve(json(server.episodeProgress));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

function videoListCalls(fetchSpy: ReturnType<typeof vi.fn>) {
  return fetchSpy.mock.calls.filter(
    ([input]) => new URL(String(input), "http://localhost").pathname === "/api/videos",
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("VideoDetailScreen watched toggle", () => {
  it("marks a local movie watched and unwatched through PATCH and invalidates library queries", async () => {
    const libraryId = "movies";
    const { fetchSpy, client } = await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch(libraryId, {
        progress: { position_seconds: 0, duration_seconds: 100 },
      }),
    );
    const invalidateSpy = vi.spyOn(client, "invalidateQueries");

    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark as watched" }));

    expect(await screen.findByRole("button", { name: "Mark as unwatched" })).toBeTruthy();
    let calls = patchCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url.pathname).toBe("/api/video-progress/movies/movie-1");
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ finished: true });
    await waitFor(() =>
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["library"] }),
    );

    fireEvent.click(screen.getByRole("button", { name: "Mark as unwatched" }));
    expect(await screen.findByRole("button", { name: "Mark as watched" })).toBeTruthy();
    calls = patchCalls(fetchSpy);
    expect(calls).toHaveLength(2);
    expect(JSON.parse(String(calls[1]?.init.body))).toEqual({ finished: false });
  });

  it("marks a Jellyfin movie unwatched with PATCH and shows the server's new state", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-movies";
    const { fetchSpy } = await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch(libraryId, {
        progress: { position_seconds: 100, duration_seconds: 100, finished: true },
      }),
    );

    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark as unwatched" }));

    expect(await screen.findByRole("button", { name: "Mark as watched" })).toBeTruthy();
    const calls = patchCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url.pathname).toBe(
      `/api/video-progress/${encodeURIComponent(libraryId)}/movie-1`,
    );
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ finished: false });
  });

  it("keeps the toggled state while refetching, then lets the refetched server value win", async () => {
    const libraryId = "movies";
    let videoCalls = 0;
    let release: (() => void) | undefined;
    const listResponse = () =>
      json(
        [
          {
            id: "movie-1",
            title: "Dune",
            year: 2024,
            revision: "etag-movie-1",
            artwork_url: `/api/video-artwork/${libraryId}/movie-1`,
            progress: { position_seconds: 0, duration_seconds: 100 },
          },
        ],
        { "X-Total-Count": "1" },
      );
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
        if (url.pathname === `/api/video-progress/${libraryId}/movie-1` && init?.method === "PATCH") {
          return Promise.resolve(
            json({ position_seconds: 100, duration_seconds: 100, finished: true }),
          );
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      },
    );

    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark as watched" }));

    // While the server is reloading, the button shows the new state, not a flicker back to the old one.
    expect(await screen.findByRole("button", { name: "Mark as unwatched" })).toBeTruthy();
    await waitFor(() => expect(release).toBeDefined());
    expect(screen.getByRole("button", { name: "Mark as unwatched" })).toBeTruthy();

    act(() => release?.());

    // The refetched server still says unfinished, so its value replaces the mutation's answer.
    expect(await screen.findByRole("button", { name: "Mark as watched" })).toBeTruthy();
  });

  it("shows an inline error on failure and keeps the old state", async () => {
    const libraryId = "movies";
    const { client } = await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      movieFetch(libraryId, {
        progress: { position_seconds: 0, duration_seconds: 100 },
        patch: () => Promise.resolve(errorJson(502, "Jellyfin sign-in expired — sign in again in Settings")),
      }),
    );
    const invalidateSpy = vi.spyOn(client, "invalidateQueries");

    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark as watched" }));

    expect(
      await screen.findByText("Jellyfin sign-in expired — sign in again in Settings"),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Mark as watched" })).toBeTruthy();
    expect(invalidateSpy).not.toHaveBeenCalled();
  });

  it("keeps a 96% local movie un-watched after the invalidated fetch and a fresh render", async () => {
    const libraryId = "movies";
    const server = {
      progress: { position_seconds: 96, duration_seconds: 100, finished: true },
      jellyfin: false,
    };
    const fetchImpl = mutableMovieFetch(libraryId, server);
    const { fetchSpy } = await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      fetchImpl,
    );

    expect(await screen.findByText("Dune")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark as unwatched" }));

    expect(await screen.findByRole("button", { name: "Mark as watched" })).toBeTruthy();
    const calls = patchCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ finished: false });
    await waitFor(() => expect(videoListCalls(fetchSpy).length).toBeGreaterThanOrEqual(2));
    expect(server.progress).toEqual({ position_seconds: 0, duration_seconds: 100 });

    cleanup();
    await renderAt(
      `/library/video/${libraryId}/movie-1`,
      "/library/video/$libraryId/$itemId",
      VideoDetailScreen,
      fetchImpl,
    );
    expect(await screen.findByRole("button", { name: "Mark as watched" })).toBeTruthy();
  });
});

interface EpisodeOptions {
  patch?: () => Promise<Response>;
}

function showFetch(libraryId: string, options: EpisodeOptions = {}) {
  const episodeProgress = new Map<string, MutableProgress>([
    ["ep-1", { position_seconds: 0, duration_seconds: 100 }],
    ["ep-2", { position_seconds: 100, duration_seconds: 100, finished: true }],
  ]);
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
      if (url.searchParams.get("show") === "series-1") {
        return Promise.resolve(
          json(
            [
              {
                id: "ep-1",
                title: "Pilot",
                episode: 1,
                artwork_url: `/api/video-artwork/${libraryId}/ep-1`,
                progress: episodeProgress.get("ep-1"),
              },
              {
                id: "ep-2",
                title: "Second",
                episode: 2,
                artwork_url: `/api/video-artwork/${libraryId}/ep-2`,
                progress: episodeProgress.get("ep-2"),
              },
            ],
            { "X-Total-Count": "2" },
          ),
        );
      }
      return Promise.resolve(json([], { "X-Total-Count": "0" }));
    }
    if (url.pathname.startsWith("/api/video-progress/")) {
      if (init?.method !== "PATCH") return Promise.resolve(new Response("method not allowed", { status: 405 }));
      if (options.patch !== undefined) return options.patch();
      const body = JSON.parse(String(init.body)) as { finished: boolean };
      const itemId = decodeURIComponent(url.pathname.split("/").pop() ?? "");
      const duration = episodeProgress.get(itemId)?.duration_seconds ?? 100;
      const next: MutableProgress = body.finished
        ? { position_seconds: duration, duration_seconds: duration, finished: true }
        : {
            position_seconds: 0,
            duration_seconds: duration,
            ...(libraryId.startsWith("jellyfin-srv:") ? { finished: false } : {}),
          };
      episodeProgress.set(itemId, next);
      return Promise.resolve(json(next));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
}

describe("ShowDetailScreen episode watched toggle", () => {
  it.each([
    ["local TV", "tv"],
    ["Jellyfin TV", "jellyfin-srv:connection-0000000001:view-tv"],
  ])("toggles an episode row without navigating (%s)", async (_label, libraryId) => {
    const { fetchSpy, client } = await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch(libraryId),
      [{ path: "/library/video/$libraryId/$itemId", component: () => <p>Episode page</p> }],
    );
    const invalidateSpy = vi.spyOn(client, "invalidateQueries");

    expect(await screen.findByText("Foundation")).toBeTruthy();
    const pilotToggle = await screen.findByRole("button", { name: "Mark Pilot as watched" });
    expect(pilotToggle.getAttribute("aria-pressed")).toBe("false");
    expect(screen.getByRole("button", { name: "Mark Second as unwatched" }).getAttribute("aria-pressed")).toBe("true");

    fireEvent.click(pilotToggle);

    expect(await screen.findByRole("button", { name: "Mark Pilot as unwatched" })).toBeTruthy();
    const calls = patchCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url.pathname).toBe(
      `/api/video-progress/${encodeURIComponent(libraryId)}/ep-1`,
    );
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ finished: true });
    expect(screen.queryByText("Episode page")).toBeNull();
    await waitFor(() =>
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["library", "episodes"] }),
    );
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["library", "show-detail"] });

    // The row still opens the episode on click.
    fireEvent.click(screen.getByText("Pilot"));
    expect(await screen.findByText("Episode page")).toBeTruthy();
  });

  it("refreshes shelf counts when an episode's watched state changes", async () => {
    const libraryId = "tv";
    const { client } = await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch(libraryId),
      [{ path: "/library/video/$libraryId/$itemId", component: () => <p>Episode page</p> }],
    );
    const invalidateSpy = vi.spyOn(client, "invalidateQueries");

    expect(await screen.findByText("Foundation")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark Pilot as watched" }));

    expect(await screen.findByRole("button", { name: "Mark Pilot as unwatched" })).toBeTruthy();
    await waitFor(() =>
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["library", "count"] }),
    );
  });

  it("shows an inline error on a failed row toggle and keeps the old state", async () => {
    const libraryId = "tv";
    await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      showFetch(libraryId, {
        patch: () => Promise.resolve(errorJson(502, "Could not update Jellyfin")),
      }),
      [{ path: "/library/video/$libraryId/$itemId", component: () => <p>Episode page</p> }],
    );

    expect(await screen.findByText("Foundation")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Mark Pilot as watched" }));

    expect(await screen.findByText("Could not update Jellyfin")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Mark Pilot as watched" })).toBeTruthy();
    expect(screen.queryByText("Episode page")).toBeNull();
  });

  it("keeps a 96% positioned Jellyfin episode un-watched after the invalidated refetch and a fresh render", async () => {
    const libraryId = "jellyfin-srv:connection-0000000001:view-tv";
    const server = {
      episodeProgress: { position_seconds: 96, duration_seconds: 100, finished: true },
    };
    const fetchImpl = mutableEpisodeShowFetch(libraryId, server);
    const { fetchSpy } = await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      fetchImpl,
      [{ path: "/library/video/$libraryId/$itemId", component: () => <p>Episode page</p> }],
    );

    expect(await screen.findByText("Foundation")).toBeTruthy();
    const toggle = await screen.findByRole("button", { name: "Mark Pilot as unwatched" });
    expect(toggle.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(toggle);

    const switched = await screen.findByRole("button", { name: "Mark Pilot as watched" });
    expect(switched.getAttribute("aria-pressed")).toBe("false");
    const calls = patchCalls(fetchSpy);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url.pathname).toBe(
      `/api/video-progress/${encodeURIComponent(libraryId)}/ep-1`,
    );
    expect(JSON.parse(String(calls[0]?.init.body))).toEqual({ finished: false });
    await waitFor(() => expect(videoListCalls(fetchSpy).length).toBeGreaterThanOrEqual(2));
    expect(server.episodeProgress).toEqual({
      position_seconds: 0,
      duration_seconds: 100,
      finished: false,
    });

    cleanup();
    await renderAt(
      `/library/show/${libraryId}/series-1`,
      "/library/show/$libraryId/$itemId",
      ShowDetailScreen,
      fetchImpl,
      [{ path: "/library/video/$libraryId/$itemId", component: () => <p>Episode page</p> }],
    );
    expect(await screen.findByText("Foundation")).toBeTruthy();
    const reloaded = await screen.findByRole("button", { name: "Mark Pilot as watched" });
    expect(reloaded.getAttribute("aria-pressed")).toBe("false");
  });
});
