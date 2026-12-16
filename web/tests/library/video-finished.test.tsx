import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { fetchEpisodes } from "../../src/features/library/api/mediaDetail";
import { fetchVideoItems } from "../../src/features/library/api/media";
import { ShowDetailScreen } from "../../src/features/library/screens/ShowDetailScreen";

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
});

describe("video finished state", () => {
  it("honours the server's finished flag and uses the server's 95% threshold", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        json(
          [
            {
              id: "a",
              title: "Flagged",
              progress: { position_seconds: 500, duration_seconds: 1000, finished: true },
            },
            {
              id: "b",
              title: "Nearly done",
              progress: { position_seconds: 955, duration_seconds: 1000 },
            },
          ],
          { "X-Total-Count": "2" },
        ),
      ),
    );
    const page = await fetchVideoItems("films");
    expect(page.items.find((item) => item.id === "a")?.finished).toBe(true);
    expect(page.items.find((item) => item.id === "b")?.finished).toBe(true);
  });

  it("retains the server's finished flag on episode detail rows", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        json([
          {
            id: "e1",
            title: "Episode one",
            progress: { position_seconds: 500, duration_seconds: 1000, finished: true },
          },
        ]),
      ),
    );
    const episodes = await fetchEpisodes("tv", "Show");
    expect(episodes[0]?.progress?.finished).toBe(true);
  });

  it("draws an episode at 95.5% as finished, matching the server", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = new URL(String(input), "http://localhost");
        if (url.pathname === "/api/video-shows") {
          return Promise.resolve(
            json([{ name: "Show", item_id: "s1", count: 1, seasons: [] }], { "X-Total-Count": "1" }),
          );
        }
        if (url.pathname === "/api/videos") {
          return Promise.resolve(
            json(
              [
                {
                  id: "e1",
                  title: "Pilot",
                  episode: 1,
                  show: "Show",
                  progress: { position_seconds: 955, duration_seconds: 1000 },
                },
              ],
              { "X-Total-Count": "1" },
            ),
          );
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      }),
    );
    const root = createRootRoute({ component: () => <Outlet /> });
    const show = createRoute({
      getParentRoute: () => root,
      path: "/library/show/$libraryId/$itemId",
      component: ShowDetailScreen,
    });
    const router = createRouter({
      routeTree: root.addChildren([show]),
      history: createMemoryHistory({ initialEntries: ["/library/show/tv/s1"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("Pilot")).toBeTruthy();
    expect(screen.getByLabelText("Finished")).toBeTruthy();
  });
});
