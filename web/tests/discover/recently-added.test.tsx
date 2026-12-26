import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  useParams,
} from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { DiscoverScreen } from "../../src/features/discover/screens/DiscoverScreen";
import { PlayerProvider } from "../../src/features/player/PlayerContext";

function json(body: unknown) {
  return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

function AudioRoute() {
  const { libraryId, itemId } = useParams({ strict: false }) as { libraryId?: string; itemId?: string };
  return <p>Audio route {`${libraryId}/${itemId}`}</p>;
}

function LibraryRoute() {
  return <p>Library route</p>;
}

async function renderDiscover(fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const discover = createRoute({ getParentRoute: () => root, path: "/discover", component: DiscoverScreen });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryRoute });
  const audio = createRoute({ getParentRoute: () => root, path: "/library/audio/$libraryId/$itemId", component: AudioRoute });
  const router = createRouter({
    routeTree: root.addChildren([discover, library, audio]),
    history: createMemoryHistory({ initialEntries: ["/discover"] }),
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

function emptyElse() {
  return Promise.resolve(json([]));
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Discover recently added", () => {
  it("asks the new endpoint and renders a mixed-media grouped entry with its count", async () => {
    const { fetchSpy } = await renderDiscover((input) => {
      const url = new URL(String(input), "http://localhost");
      switch (url.pathname) {
        case "/api/reading":
        case "/api/audio-progress":
        case "/api/video-progress":
        case "/api/libraries":
          return emptyElse();
        case "/api/recently-added":
          return Promise.resolve(
            json([
              {
                id: "music:album:night-drive",
                library_id: "music",
                library_name: "Music",
                kind: "music",
                entry_kind: "album",
                title: "Night Drive",
                subtitle: "Nova",
                artwork_url: "/art/night-drive.jpg",
                added_at: 1798110000000,
                count: 12,
                item_id: "track-1",
              },
            ]),
          );
        default:
          return Promise.resolve(new Response("not found", { status: 404 }));
      }
    });

    expect(await screen.findByRole("heading", { name: "Recently added" })).toBeTruthy();
    const card = await screen.findByRole("button", { name: /Night Drive/ });
    expect(within(card).getByText("Nova")).toBeTruthy();
    expect(within(card).getByText("12")).toBeTruthy();
    expect(card.querySelector("img")?.getAttribute("src")).toBe("/art/night-drive.jpg");

    const recentCall = fetchSpy.mock.calls.find(([input]) => String(input).startsWith("/api/recently-added"));
    expect(recentCall).toBeDefined();
    expect(String(recentCall?.[0])).toContain("limit=20");

    fireEvent.click(card);
    expect(await screen.findByText("Audio route music/track-1")).toBeTruthy();
  });

  it("hides the row completely when nothing was added in the last 30 days", async () => {
    await renderDiscover((input) => {
      const url = new URL(String(input), "http://localhost");
      switch (url.pathname) {
        case "/api/reading":
          return Promise.resolve(
            json([
              {
                id: "b1",
                title: "Dune",
                authors: ["Frank Herbert"],
                library_id: "books",
                library_kind: "books",
                cover_url: "/dune.jpg",
                fraction: 0.25,
                updated_at: 1,
              },
            ]),
          );
        case "/api/audio-progress":
        case "/api/video-progress":
        case "/api/libraries":
        case "/api/recently-added":
          return emptyElse();
        default:
          return Promise.resolve(new Response("not found", { status: 404 }));
      }
    });

    expect(await screen.findByRole("heading", { name: "Continue reading" })).toBeTruthy();
    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: "Recently added" })).toBeNull();
      expect(screen.queryByRole("list", { name: "Recently added" })).toBeNull();
    });
  });
});
