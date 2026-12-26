import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { PlayerProvider, usePlayer, type NowPlayingTrack } from "../../src/features/player/PlayerContext";
import { AudioDetailScreen } from "../../src/features/library/screens/AudioDetailScreen";

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function track(id: string, libraryId: string, title: string): NowPlayingTrack {
  return { id, libraryId, title, subtitle: "", coverUrl: "", streamUrl: `/stream/${libraryId}/${id}` };
}

async function renderAudioDetail(libraryId: string, itemId: string) {
  let player!: ReturnType<typeof usePlayer>;
  function Probe() {
    player = usePlayer();
    return null;
  }
  const libraries = [
    { id: "lib-a", name: "Library A", kind: "audiobooks", count: 1 },
    { id: "lib-b", name: "Library B", kind: "audiobooks", count: 1 },
  ];
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/audio") {
        if (url.searchParams.get("library") === libraryId) {
          return Promise.resolve(
            json(
              [{ id: itemId, title: "Title B", artist: "Artist", stream_url: "/stream/b" }],
              { "X-Total-Count": "1" },
            ),
          );
        }
        return Promise.resolve(json([], { "X-Total-Count": "0" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    }),
  );
  const root = createRootRoute({ component: () => <Outlet /> });
  const route = createRoute({
    getParentRoute: () => root,
    path: "/library/audio/$libraryId/$itemId",
    component: AudioDetailScreen,
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: [`/library/audio/${libraryId}/${itemId}`] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <PlayerProvider>
        <Probe />
        <RouterProvider router={router} />
      </PlayerProvider>
    </QueryClientProvider>,
  );
  return { getPlayer: () => player };
}

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("AudioDetailScreen track identity", () => {
  it("does not treat a same-id track in another library as the playing track", async () => {
    const { getPlayer } = await renderAudioDetail("lib-b", "shared");
    expect(await screen.findByText("Title B")).toBeTruthy();

    act(() => getPlayer().play(track("shared", "lib-a", "Title A")));
    expect(getPlayer().isPlaying).toBe(true);

    expect(await screen.findByRole("button", { name: "Play" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    expect(getPlayer().track?.libraryId).toBe("lib-b");
    expect(getPlayer().track?.title).toBe("Title B");
  });

  it("matches the current queue entry by library and id, so Up next excludes the current track", async () => {
    const { getPlayer } = await renderAudioDetail("lib-b", "shared");
    expect(await screen.findByText("Title B")).toBeTruthy();

    act(() =>
      getPlayer().playQueue(
        [track("shared", "lib-a", "Title A"), track("shared", "lib-b", "Title B"), track("c", "lib-b", "Title C")],
        1,
      ),
    );

    const section = screen.getByRole("heading", { name: "Up next" }).parentElement as HTMLElement;
    expect(within(section).getByText("Title C")).toBeTruthy();
    expect(within(section).queryByText("Title B")).toBeNull();
  });
});
