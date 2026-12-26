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
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";

const { VideoDetailScreen } = await import("../../src/features/library/screens/VideoDetailScreen");

const item = {
  id: "movie-1",
  title: "Overdrive",
  revision: "rev-1",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  progress: { position_seconds: 125, duration_seconds: 6000 },
  audio_streams: [{ index: 1, default: true }],
  subtitle_streams: [{ index: 3, language: "eng", text: true }],
};

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

async function renderDetail(
  libraryId: string,
  responseItem: Record<string, unknown>,
  subtitleResponse?: () => Response,
) {
  const subtitleRequests: URL[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/videos" && url.searchParams.get("library") === libraryId) {
        return Promise.resolve(json([responseItem], { "X-Total-Count": "1" }));
      }
      if (url.pathname.startsWith("/api/video-subtitles/")) {
        subtitleRequests.push(url);
        return Promise.resolve(subtitleResponse?.() ?? new Response("not found", { status: 404 }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    }),
  );
  const root = createRootRoute({ component: () => <Outlet /> });
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: VideoDetailScreen,
  });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    component: () => <div>player stub</div>,
  });
  const router = createRouter({
    routeTree: root.addChildren([detail, play]),
    history: createMemoryHistory({ initialEntries: [`/library/video/${libraryId}/movie-1`] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  expect(await screen.findByText("Overdrive")).toBeTruthy();
  return { router, subtitleRequests };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("detail screen subtitle preparation", () => {
  it("prepares only the window at the resume position for a remote item and never a whole-file URL", async () => {
    const { subtitleRequests } = await renderDetail("jellyfin-srv:conn-1:view-movies", item);
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "ENG" }));
    await waitFor(() => expect(subtitleRequests).toHaveLength(1));
    expect(subtitleRequests[0]!.searchParams.get("window_start")).toBe("120");
    expect(subtitleRequests[0]!.searchParams.get("window_end")).toBe("180");
    expect(subtitleRequests.every((url) => url.searchParams.has("window_start") && url.searchParams.has("window_end"))).toBe(true);
  });

  it("uses the start window when there is no resume position", async () => {
    const { subtitleRequests } = await renderDetail("jellyfin-srv:conn-1:view-movies", {
      ...item,
      progress: undefined,
    });
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "ENG" }));
    await waitFor(() => expect(subtitleRequests).toHaveLength(1));
    expect(subtitleRequests[0]!.searchParams.get("window_start")).toBe("0");
    expect(subtitleRequests[0]!.searchParams.get("window_end")).toBe("60");
  });

  it("drains the remote window body so the server finishes and caches it", async () => {
    const encoder = new TextEncoder();
    const chunks = [
      encoder.encode("WEBVTT\n\n"),
      encoder.encode("00:02:00.000 --> 00:02:01.000\nresume line\n"),
    ];
    let nextChunk = 0;
    let finished = false;
    let cancelled = false;
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        const chunk = chunks[nextChunk];
        if (chunk !== undefined) {
          controller.enqueue(chunk);
          nextChunk += 1;
          return;
        }
        finished = true;
        controller.close();
      },
      cancel() {
        cancelled = true;
      },
    });
    const { subtitleRequests } = await renderDetail(
      "jellyfin-srv:conn-1:view-movies",
      item,
      () => new Response(stream, { status: 200, headers: { "Content-Type": "text/vtt; charset=utf-8" } }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "ENG" }));
    await waitFor(() => expect(subtitleRequests).toHaveLength(1));
    await waitFor(() => expect(finished).toBe(true));
    expect(cancelled).toBe(false);
  });

  it("keeps the existing whole-track prefetch for local libraries", async () => {
    const { subtitleRequests } = await renderDetail("films", item);
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "ENG" }));
    await waitFor(() => expect(subtitleRequests).toHaveLength(1));
    expect(subtitleRequests[0]!.pathname).toContain("/api/video-subtitles/films/movie-1/3.vtt");
    expect(subtitleRequests[0]!.searchParams.has("window_start")).toBe(false);
  });
});
