import { afterEach, describe, expect, it, vi } from "vitest";
import { saveVideoSeek } from "../../src/features/library/api/videoProgress";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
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
