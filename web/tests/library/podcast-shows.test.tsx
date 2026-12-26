// tests/library/podcast-shows.test.tsx — the podcast "Shows" browse mode draws the shared square group cards in
// grid layout and the shared media rows (with square artwork) in list layout, with counts, empty state and open.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PodcastShows } from "../../src/features/library/PodcastShows";
import mediaListStyles from "../../src/ui/MediaList.module.css";

const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });

function renderShows(layout: "grid" | "list", onOpen: (id: string, title: string) => void = () => {}) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <PodcastShows layout={layout} onOpen={onOpen} />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("PodcastShows", () => {
  it("renders shows as square group cards with episode counts and opens the chosen show", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        json([
          { id: "feed-1", title: "The Long Show", artwork_url: "/art1.jpg", episode_count: 12 },
          { id: "feed-2", title: "Solo", artwork_url: "", episode_count: 1 },
        ]),
      ),
    );
    const opened: [string, string][] = [];
    renderShows("grid", (id, title) => opened.push([id, title]));

    const show = await screen.findByRole("button", { name: /The Long Show/ });
    expect(show.textContent).toContain("12 episodes");
    expect(show.querySelector("[data-artwork-ratio]")?.getAttribute("data-artwork-ratio")).toBe("1x1");
    expect(show.querySelector("[data-artwork-image]")?.getAttribute("src")).toBe("/art1.jpg");
    expect(screen.getByRole("button", { name: /Solo/ }).textContent).toContain("1 episode");
    fireEvent.click(show);
    expect(opened).toEqual([["feed-1", "The Long Show"]]);
  });

  it("renders shows through the shared media rows with square artwork in list layout", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => json([{ id: "feed-1", title: "The Long Show", artwork_url: "/art1.jpg", episode_count: 12 }])),
    );
    const opened: [string, string][] = [];
    renderShows("list", (id, title) => opened.push([id, title]));

    const row = await screen.findByRole("button", { name: /The Long Show/ });
    expect(row.closest('[role="list"]')).not.toBeNull();
    expect(row.textContent).toContain("12 episodes");
    expect(row.querySelector("img")?.parentElement?.className).toContain(mediaListStyles.thumbSquare);
    fireEvent.click(row);
    expect(opened).toEqual([["feed-1", "The Long Show"]]);
  });

  it("shows the shared empty state when no podcasts are subscribed", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => json([])));
    renderShows("grid");
    expect(await screen.findByText("No podcasts subscribed yet.")).toBeTruthy();
  });
});
