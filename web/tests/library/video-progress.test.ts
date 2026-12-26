import { afterEach, describe, expect, it, vi } from "vitest";
import { setVideoWatched, saveVideoProgress, saveVideoSeek } from "../../src/features/library/api/videoProgress";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("setVideoWatched", () => {
  it("PATCHes finished and parses the returned progress, including optional status fields", async () => {
    const fetchSpy = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          position_seconds: 5400,
          duration_seconds: 5400,
          finished: true,
          dismissed: false,
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );
    vi.stubGlobal("fetch", fetchSpy);

    const progress = await setVideoWatched(
      "jellyfin-srv:connection-1:view-movies",
      "movie-1",
      true,
    );
    const [path, init] = fetchSpy.mock.calls[0] as [string, RequestInit];
    expect(path).toBe(
      "/api/video-progress/jellyfin-srv%3Aconnection-1%3Aview-movies/movie-1",
    );
    expect(init.method).toBe("PATCH");
    expect(JSON.parse(String(init.body))).toEqual({ finished: true });
    expect(progress.finished).toBe(true);
    expect(progress.dismissed).toBe(false);
  });

  it("accepts a local un-finish response where the omitted finished field means false", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ position_seconds: 0, duration_seconds: 100 }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );

    const progress = await setVideoWatched("movies", "movie-1", false);
    expect(progress.finished).toBeUndefined();
    expect(progress.position_seconds).toBe(0);
  });
});

describe("saveVideoProgress", () => {
  it("sends keepalive when the final save is for a page being backgrounded", async () => {
    const fetchSpy = vi.fn((...args: [RequestInfo | URL, RequestInit?]) => {
      void args;
      return Promise.resolve(
        new Response(JSON.stringify({}), { status: 200, headers: { "Content-Type": "application/json" } }),
      );
    });
    vi.stubGlobal("fetch", fetchSpy);
    await saveVideoProgress(
      { libraryId: "films", itemId: "a", positionSeconds: 30, durationSeconds: 6000 },
      { keepalive: true },
    );
    expect(fetchSpy.mock.calls[0]?.[1]?.keepalive).toBe(true);

    fetchSpy.mockClear();
    await saveVideoProgress({ libraryId: "films", itemId: "a", positionSeconds: 31, durationSeconds: 6000 });
    expect(fetchSpy.mock.calls[0]?.[1]?.keepalive).toBeUndefined();
  });
});

describe("saveVideoSeek", () => {
  it("quotes the revision the caller read instead of re-reading one that could have moved", async () => {
    const fetchSpy = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { "Content-Type": "application/json" } }));
    vi.stubGlobal("fetch", fetchSpy);

    await saveVideoSeek(
      { libraryId: "films", itemId: "a", positionSeconds: 900, durationSeconds: 6000, mediaRevision: "r1" },
      4,
    );
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const [path, init] = fetchSpy.mock.calls[0] as [string, RequestInit];
    expect(path).toBe("/api/video-progress/films/a");
    expect(JSON.parse(String(init.body))).toEqual({
      position_seconds: 900,
      duration_seconds: 6000,
      expected_revision: 4,
      explicit_seek: true,
      expected_media_revision: "r1",
    });
  });
});
