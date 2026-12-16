import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "../../src/lib/http";
import type {} from "../../src/app/router";

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);
vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.reject(new Error("not needed for DirectPlay")),
  nativeHlsSupport: () => false,
}));

const { VideoPlayerScreen } = await import("../../src/features/library/screens/VideoPlayerScreen");

beforeEach(() => {
  progressApi.fetchVideoProgress.mockReset();
  progressApi.saveVideoProgress.mockReset();
  progressApi.saveVideoSeek.mockReset();
  progressApi.fetchVideoProgress.mockResolvedValue({
    position_seconds: 1200,
    duration_seconds: 6000,
    revision: 7,
  });
  progressApi.saveVideoProgress.mockRejectedValue(
    new HttpError(409, "/api/video-progress/films/a-film", "video progress changed on another device"),
  );
  progressApi.saveVideoSeek.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("VideoPlayerScreen restart", () => {
  it("keeps ?restart=1 checkpoints by seeking against the real server position", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify([
            {
              id: "a-film",
              title: "A film",
              duration_seconds: 6000,
              stream_url: "/api/video-stream/films/a-film",
              revision: "r1",
              progress: { position_seconds: 1200, duration_seconds: 6000 },
            },
          ]),
          { status: 200, headers: { "Content-Type": "application/json", "X-Total-Count": "1" } },
        ),
      ),
    );
    const root = createRootRoute({ component: () => <Outlet /> });
    const play = createRoute({
      getParentRoute: () => root,
      path: "/play/$libraryId/$itemId",
      component: VideoPlayerScreen,
    });
    const router = createRouter({
      routeTree: root.addChildren([play]),
      history: createMemoryHistory({ initialEntries: ["/play/films/a-film?restart=1"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );
    await screen.findByText("A film");
    const video = container.querySelector("video")!;
    Object.defineProperty(video, "duration", { configurable: true, value: 6000 });
    Object.defineProperty(video, "currentTime", { configurable: true, writable: true, value: 300 });

    act(() => {
      video.dispatchEvent(new Event("pause"));
    });
    await waitFor(() =>
      expect(progressApi.saveVideoSeek).toHaveBeenCalledWith(
        expect.objectContaining({ positionSeconds: 300 }),
        7,
      ),
    );
  });
});
