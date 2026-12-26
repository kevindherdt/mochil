import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchContinueWatching } from "../../src/features/discover/api/progress";

function json(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("fetchContinueWatching titles", () => {
  it("titles an episode by its show, strips a trailing bracketed year and keeps the episode line", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        json([
          {
            id: "ep1",
            library_id: "tv",
            title: "Baki Hanma - S01E01 - The World's Strongest Senior WEBRip-1080p",
            show: "Baki Hanma (2018)",
            season: 1,
            episode: 1,
            episode_title: "The World's Strongest Senior",
            progress: { position_seconds: 60, duration_seconds: 1200 },
          },
        ]),
      ),
    );

    const [item] = await fetchContinueWatching();
    expect(item?.title).toBe("Baki Hanma");
    expect(item?.episodeCode).toBe("S1E1");
    expect(item?.episodeTitle).toBe("The World's Strongest Senior");
  });

  it("lets a title set by hand win over the show name", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        json([
          {
            id: "ep1",
            library_id: "tv",
            title: "Raw file name",
            show: "Baki Hanma (2018)",
            season: 1,
            episode: 1,
            episode_title: "Episode One",
            metadata_override: { title: "My Own Title" },
          },
        ]),
      ),
    );

    const [item] = await fetchContinueWatching();
    expect(item?.title).toBe("My Own Title");
  });

  it("keeps the stored title for an episode with no show name and for a film", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        json([
          {
            id: "ep-no-show",
            library_id: "tv",
            title: "Unmatched - S01E01",
            season: 1,
            episode: 1,
            episode_title: "Pilot",
          },
          {
            id: "film",
            library_id: "movies",
            title: "Dune (2021)",
            year: 2021,
          },
        ]),
      ),
    );

    const items = await fetchContinueWatching();
    expect(items[0]?.title).toBe("Unmatched - S01E01");
    expect(items[1]?.title).toBe("Dune (2021)");
    expect(items[1]?.episodeCode).toBe("");
  });
});
