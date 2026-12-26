import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  useParams,
  useSearch,
} from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { DiscoverScreen } from "../../src/features/discover/screens/DiscoverScreen";
import { BrowseLibraries } from "../../src/features/discover/BrowseLibraries";
import { PlayerProvider } from "../../src/features/player/PlayerContext";
import mediaCardStyles from "../../src/ui/MediaCard.module.css";

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function VideoRoute() {
  const { libraryId, itemId } = useParams({ strict: false }) as { libraryId?: string; itemId?: string };
  return <p>Video route {`${libraryId}/${itemId}`}</p>;
}

function LibraryRoute() {
  const search = useSearch({ strict: false }) as { conn?: string; lib?: string };
  return <p>Library route {search.conn !== undefined ? `conn ${search.conn}` : search.lib}</p>;
}

async function renderDiscover(fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const discover = createRoute({ getParentRoute: () => root, path: "/discover", component: DiscoverScreen });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryRoute });
  const video = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: VideoRoute,
  });
  const router = createRouter({
    routeTree: root.addChildren([discover, library, video]),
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

async function renderBrowseLibraries(
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
) {
  vi.stubGlobal("fetch", vi.fn(fetchImpl));
  const root = createRootRoute({ component: () => <Outlet /> });
  const discover = createRoute({ getParentRoute: () => root, path: "/discover", component: BrowseLibraries });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryRoute });
  const router = createRouter({
    routeTree: root.addChildren([discover, library]),
    history: createMemoryHistory({ initialEntries: ["/discover"] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("DiscoverScreen content-first cards", () => {
  it("draws Continue watching with the landscape card, clean episode title and opens the item", async () => {
    await renderDiscover((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/reading") return Promise.resolve(json([]));
      if (url.pathname === "/api/audio-progress") return Promise.resolve(json([]));
      if (url.pathname === "/api/libraries") return Promise.resolve(json([]));
      if (url.pathname === "/api/books" || url.pathname === "/api/recently-added") return Promise.resolve(json([]));
      if (url.pathname === "/api/video-progress") {
        return Promise.resolve(
          json([
            {
              id: "ep1",
              library_id: "tv",
              title: "Baki Hanma - S01E01 - The World's Strongest Senior WEBRip-1080p",
              show: "Baki Hanma (2018)",
              season: 1,
              episode: 1,
              episode_title: "The World's Strongest Senior",
              backdrop_url: "/backdrop/ep1.jpg",
              artwork_url: "/art/ep1.jpg",
              progress: { position_seconds: 1500, duration_seconds: 9000 },
            },
            {
              id: "ep2",
              library_id: "tv",
              title: "Manual Override Episode",
              show: "Baki Hanma",
              season: 1,
              episode: 2,
              episode_title: "Second",
              metadata_override: { title: "My Own Title" },
              backdrop_url: "/backdrop/ep2.jpg",
              artwork_url: "/art/ep2.jpg",
              progress: { position_seconds: 60, duration_seconds: 1200 },
            },
          ]),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { name: "Continue watching" })).toBeTruthy();
    const card = await screen.findByRole("button", { name: /Baki Hanma/ });
    const rail = card.closest<HTMLElement>('[role="list"]');
    expect(rail?.getAttribute("data-variant")).toBe("wide");
    if (rail === null) throw new Error("Continue watching card is not inside its rail");
    expect(within(card).getByText("Baki Hanma")).toBeTruthy();
    expect(within(card).getByText("S1E1 · The World's Strongest Senior")).toBeTruthy();
    expect(within(card).getByText("2 h 5 min left")).toBeTruthy();
    expect(card.querySelector("img[data-artwork-image]")?.getAttribute("src")).toBe("/backdrop/ep1.jpg");
    expect(within(card).getByRole("progressbar").getAttribute("aria-valuenow")).toBe("17");

    // A title set by hand still wins over the show name.
    const manual = within(rail).getByRole("button", { name: /My Own Title/ });
    expect(within(manual).queryByText("Manual Override Episode")).toBeNull();

    fireEvent.click(card);
    expect(await screen.findByText("Video route tv/ep1")).toBeTruthy();
  });

  it("draws Continue listening and Continue watching through the same wide rail and 16:9 card", async () => {
    await renderDiscover((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/reading") return Promise.resolve(json([]));
      if (url.pathname === "/api/libraries" || url.pathname === "/api/books") return Promise.resolve(json([]));
      if (url.pathname === "/api/audio-progress") {
        return Promise.resolve(
          json([
            {
              id: "ep1",
              library_id: "podcasts",
              library_kind: "podcasts",
              title: "Merlin: Call of the Wyllt",
              artist: "Myths and Legends",
              artwork_url: "/art/ep1",
              stream_url: "/stream/ep1",
              duration_seconds: 3600,
              progress: { position_seconds: 900, duration_seconds: 3600 },
            },
          ]),
        );
      }
      if (url.pathname === "/api/video-progress") {
        return Promise.resolve(
          json([
            {
              id: "film1",
              library_id: "movies",
              title: "Dune",
              backdrop_url: "/backdrop/film1.jpg",
              artwork_url: "/art/film1.jpg",
              progress: { position_seconds: 600, duration_seconds: 3600 },
            },
          ]),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const audioCard = await screen.findByRole("button", { name: /Merlin: Call of the Wyllt/ });
    const videoCard = await screen.findByRole("button", { name: /Dune/ });
    expect(audioCard.closest('[role="list"]')?.getAttribute("data-variant")).toBe("wide");
    expect(videoCard.closest('[role="list"]')?.getAttribute("data-variant")).toBe("wide");
    expect(audioCard.className).toBe(videoCard.className);
    expect(audioCard.querySelector("[data-artwork-ratio]")?.getAttribute("data-artwork-ratio")).toBe("16x9");
    expect(videoCard.querySelector("[data-artwork-ratio]")?.getAttribute("data-artwork-ratio")).toBe("16x9");
    expect(audioCard.querySelector("[data-artwork-whole]")).not.toBeNull();
    expect(videoCard.querySelector("[data-artwork-whole]")).toBeNull();
  });

  it("keeps the kind glyph on a mixed Continue reading row", async () => {
    await renderDiscover((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/reading") {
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
      }
      if (url.pathname === "/api/audio-progress" || url.pathname === "/api/video-progress") return Promise.resolve(json([]));
      if (url.pathname === "/api/libraries" || url.pathname === "/api/books" || url.pathname === "/api/recently-added") return Promise.resolve(json([]));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const card = await screen.findByRole("button", { name: /Dune/ });
    expect(card.querySelector("[data-kind-glyph]")).not.toBeNull();
  });

  it("renders one Browse libraries card per shelf group, including a collapsed Jellyfin connection", async () => {
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 4 },
      {
        id: "jellyfin-srv:conn:movies",
        name: "Movies",
        kind: "movies",
        count: 3,
        jellyfin_connection_id: "conn",
        jellyfin_connection_name: "AIOStreams",
      },
      {
        id: "jellyfin-srv:conn:tv",
        name: "TV",
        kind: "tv",
        count: 2,
        jellyfin_connection_id: "conn",
        jellyfin_connection_name: "AIOStreams",
      },
      { id: "music", name: "Music", kind: "music", count: 10 },
    ];
    await renderDiscover((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/reading" || url.pathname === "/api/audio-progress" || url.pathname === "/api/video-progress") {
        return Promise.resolve(json([]));
      }
      if (url.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (url.pathname === "/api/books") {
        if (url.searchParams.get("library") === "books") {
          return Promise.resolve(
            json(
              [{ id: "b1", title: "Dune", authors: [], library_id: "books", library_kind: "books", cover_url: "/books-cover.jpg" }],
              { "X-Total-Count": "4" },
            ),
          );
        }
        return Promise.resolve(json([], { "X-Total-Count": "0" }));
      }
      if (url.pathname === "/api/videos") {
        return Promise.resolve(
          json([{ id: "m1", title: "Film", artwork_url: "/movie-cover.jpg" }], { "X-Total-Count": "3" }),
        );
      }
      if (url.pathname === "/api/audio") {
        return Promise.resolve(
          json([{ id: "a1", title: "Track", artwork_url: "/music-cover.jpg" }], { "X-Total-Count": "10" }),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByRole("heading", { name: "Browse libraries" })).toBeTruthy();
    const rail = screen.getByRole("list", { name: "Browse libraries" });
    const cards = within(rail).getAllByRole("button");
    expect(cards).toHaveLength(3);

    const booksCard = within(rail).getByRole("button", { name: /Books/ });
    expect(within(booksCard).getByText("4 items")).toBeTruthy();
    const jellyfinCard = within(rail).getByRole("button", { name: /AIOStreams/ });
    expect(within(jellyfinCard).queryByText("Movies")).toBeNull();
    expect(within(jellyfinCard).queryByText("Shows")).toBeNull();
    expect(within(jellyfinCard).getByText("5 items")).toBeTruthy();
    expect(within(rail).getAllByRole("button", { name: /AIOStreams/ })).toHaveLength(1);
    const musicCard = within(rail).getByRole("button", { name: /Music/ });
    expect(within(musicCard).getByText("10 items")).toBeTruthy();

    await waitFor(() => {
      expect(booksCard.querySelector("img")?.getAttribute("src")).toBe("/books-cover.jpg");
      expect(jellyfinCard.querySelector("img")?.getAttribute("src")).toBe("/movie-cover.jpg");
      expect(musicCard.querySelector("img")?.getAttribute("src")).toBe("/music-cover.jpg");
    });

    fireEvent.click(jellyfinCard);
    expect(await screen.findByText("Library route conn conn")).toBeTruthy();
  });

  it("falls back cleanly when a shelf has no artwork or the poster request fails", async () => {
    await renderBrowseLibraries((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "movies", name: "Films", kind: "movies", count: 2 }]));
      }
      if (url.pathname === "/api/videos") return Promise.resolve(new Response("boom", { status: 500 }));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const card = await screen.findByRole("button", { name: /Films/ });
    expect(within(card).getByText("2 items")).toBeTruthy();
    expect(card.querySelector("img")).toBeNull();
    expect(card.querySelector("svg")).not.toBeNull();
    const fallback = card.querySelector("[data-artwork-fallback]");
    expect(fallback?.getAttribute("data-title")).toBe("Films");

    fireEvent.click(card);
    expect(await screen.findByText("Library route movies")).toBeTruthy();
  });

  it("reads the shared media card, the wide rail and whole artwork for podcast and music shelves only", async () => {
    await renderBrowseLibraries((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(
          json([
            { id: "books", name: "Books", kind: "books", count: 4 },
            { id: "movies", name: "Films", kind: "movies", count: 2 },
            { id: "music", name: "Music", kind: "music", count: 10 },
            { id: "podcasts", name: "Podcasts", kind: "podcasts", count: 3 },
          ]),
        );
      }
      if (url.pathname === "/api/books") {
        return Promise.resolve(
          json(
            [{ id: "b1", title: "Dune", authors: [], library_id: "books", library_kind: "books", cover_url: "/books-cover.jpg" }],
            { "X-Total-Count": "4" },
          ),
        );
      }
      if (url.pathname === "/api/videos") {
        return Promise.resolve(json([{ id: "m1", title: "Film", artwork_url: "/movie-cover.jpg" }], { "X-Total-Count": "2" }));
      }
      if (url.pathname === "/api/audio") {
        return Promise.resolve(json([{ id: "a1", title: "Track", artwork_url: "/audio-cover.jpg" }], { "X-Total-Count": "10" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const rail = await screen.findByRole("list", { name: "Browse libraries" });
    const booksCard = within(rail).getByRole("button", { name: /Books/ });
    const moviesCard = within(rail).getByRole("button", { name: /Films/ });
    const musicCard = within(rail).getByRole("button", { name: /Music/ });
    const podcastsCard = within(rail).getByRole("button", { name: /Podcasts/ });
    await waitFor(() => {
      expect(musicCard.querySelector("img[data-artwork-image]")?.getAttribute("src")).toBe("/audio-cover.jpg");
      expect(podcastsCard.querySelector("img[data-artwork-image]")?.getAttribute("src")).toBe("/audio-cover.jpg");
      expect(booksCard.querySelector("img[data-artwork-image]")?.getAttribute("src")).toBe("/books-cover.jpg");
      expect(moviesCard.querySelector("img[data-artwork-image]")?.getAttribute("src")).toBe("/movie-cover.jpg");
    });
    expect(booksCard.querySelector("[data-artwork-whole]")).toBeNull();
    expect(moviesCard.querySelector("[data-artwork-whole]")).toBeNull();
    expect(musicCard.querySelector("[data-artwork-whole]")).not.toBeNull();
    expect(podcastsCard.querySelector("[data-artwork-whole]")).not.toBeNull();
    // Same portrait frame for every card, so the row stays even.
    for (const card of [booksCard, moviesCard, musicCard, podcastsCard]) {
      expect(card.querySelector("[data-artwork-ratio]")?.getAttribute("data-artwork-ratio")).toBe("2x3");
    }
  });

  it("draws Browse libraries through the shared media card with the type word and no inline card styles", async () => {
    await renderBrowseLibraries((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "tv-shows", name: "Television", kind: "tv", count: 41 }]));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    const rail = await screen.findByRole("list", { name: "Browse libraries" });
    const card = within(rail).getByRole("button", { name: /Television/ });
    expect(card.className).toContain(mediaCardStyles.card);
    expect(card.firstElementChild?.className).toContain(mediaCardStyles.art);
    expect(within(card).getByText("Shows, 41 items")).toBeTruthy();
    expect(card.querySelector("[data-artwork-fallback]")?.getAttribute("data-title")).toBe("Television");
    expect(rail.querySelector("[style]")).toBeNull();
  });

  it("renders nothing when the server has no shelves", async () => {
    await renderBrowseLibraries((input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") return Promise.resolve(json([]));
      return Promise.resolve(new Response("not found", { status: 404 }));
    });
    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: "Browse libraries" })).toBeNull();
      expect(screen.queryByRole("list", { name: "Browse libraries" })).toBeNull();
    });
  });
});
