// tests/discover/discover-redesign.test.tsx — Discover redesign (step 4 of 5, 24 Dec 2026).
//
// Covers the hero's recency and resume targets for each media kind, the combined Pick up row only when all three
// sources have last-used times, hidden empty rows, the Recently added heading link, failure isolation with Retry,
// and the single h1 on every page state.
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
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { DiscoverScreen } from "../../src/features/discover/screens/DiscoverScreen";
import { PlayerProvider } from "../../src/features/player/PlayerContext";

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function RouteText({ label }: { label: string }) {
  const params = useParams({ strict: false }) as Record<string, string>;
  return <p>{`${label} route ${Object.values(params).filter((value) => typeof value === "string").join("/")}`}</p>;
}

async function renderDiscover(fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const discover = createRoute({ getParentRoute: () => root, path: "/discover", component: DiscoverScreen });
  const library = createRoute({
    getParentRoute: () => root,
    path: "/library",
    component: () => <RouteText label="Library" />,
  });
  const book = createRoute({
    getParentRoute: () => root,
    path: "/library/book/$libraryId/$bookId",
    component: () => <RouteText label="Book" />,
  });
  const video = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: () => <RouteText label="Video" />,
  });
  const audio = createRoute({
    getParentRoute: () => root,
    path: "/library/audio/$libraryId/$itemId",
    component: () => <RouteText label="Audio" />,
  });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    component: () => <RouteText label="Play" />,
  });
  const router = createRouter({
    routeTree: root.addChildren([discover, library, book, video, audio, play]),
    history: createMemoryHistory({ initialEntries: ["/discover"] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={client}>
      <PlayerProvider>
        <RouterProvider router={router} />
      </PlayerProvider>
    </QueryClientProvider>,
  );
  return { fetchSpy, view };
}

const READING = {
  id: "book1",
  title: "Dune",
  authors: ["Frank Herbert"],
  library_id: "books",
  library_kind: "books",
  cover_url: "/covers/dune.jpg",
  read_url: "/reader/books/book1",
  fraction: 0.25,
  updated_at: 1_700_000_000_000,
};

const AUDIO = {
  id: "ep1",
  library_id: "podcasts",
  library_kind: "podcasts",
  title: "Merlin: Call of the Wyllt",
  artist: "Myths and Legends",
  artwork_url: "/art/ep1.jpg",
  stream_url: "/stream/ep1",
  duration_seconds: 3600,
  progress: { position_seconds: 900, duration_seconds: 3600, updated_at: 1_700_000_200 },
};

const VIDEO = {
  id: "ep9",
  library_id: "tv",
  library_kind: "tv",
  title: "Winter Grammar",
  show: "Winter Grammar",
  season: 1,
  episode: 4,
  episode_title: "The Unsaid",
  backdrop_url: "/backdrop/wg.jpg",
  artwork_url: "/art/wg.jpg",
  progress: { position_seconds: 1200, duration_seconds: 2700, updated_at: 1_700_000_100 },
};

const RECENT = {
  id: "book:new",
  library_id: "books",
  library_name: "Books",
  kind: "books",
  entry_kind: "book",
  title: "Salt Harbour",
  subtitle: "Emil Prosser",
  artwork_url: "/art/salt.jpg",
  added_at: 1_700_000_000_000,
  count: 1,
  item_id: "new-book",
};

const LIBRARIES = [{ id: "books", name: "Books", kind: "books", count: 0 }];

interface Sources {
  reading?: unknown[] | "fail";
  listening?: unknown[] | "fail";
  watching?: unknown[] | "fail";
  recent?: unknown[] | "fail";
  libraries?: unknown[] | "fail";
}

function fetchFor(sources: Sources) {
  return (input: RequestInfo | URL): Promise<Response> => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname === "/api/reading") {
      return sources.reading === "fail"
        ? Promise.resolve(new Response("boom", { status: 500 }))
        : Promise.resolve(json(sources.reading ?? []));
    }
    if (url.pathname === "/api/audio-progress") {
      return sources.listening === "fail"
        ? Promise.resolve(new Response("boom", { status: 500 }))
        : Promise.resolve(json(sources.listening ?? []));
    }
    if (url.pathname === "/api/video-progress") {
      return sources.watching === "fail"
        ? Promise.resolve(new Response("boom", { status: 500 }))
        : Promise.resolve(json(sources.watching ?? []));
    }
    if (url.pathname === "/api/recently-added") {
      return sources.recent === "fail"
        ? Promise.resolve(new Response("boom", { status: 500 }))
        : Promise.resolve(json(sources.recent ?? []));
    }
    if (url.pathname === "/api/libraries") {
      return sources.libraries === "fail"
        ? Promise.resolve(new Response("boom", { status: 500 }))
        : Promise.resolve(json(sources.libraries ?? []));
    }
    if (url.pathname === "/api/books" || url.pathname === "/api/videos" || url.pathname === "/api/audio") {
      return Promise.resolve(json([], { "X-Total-Count": "0" }));
    }
    return Promise.resolve(new Response("not found", { status: 404 }));
  };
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

describe("Discover hero", () => {
  it("opens on the most recently used book and continues reading via the reader link with a progress ring", async () => {
    await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_300_000 }],
        listening: [AUDIO],
        watching: [VIDEO],
        recent: [RECENT],
        libraries: LIBRARIES,
      }),
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Dune" })).toBeTruthy();
    const hero = document.querySelector<HTMLElement>("[data-detail-header]")!;
    expect(within(hero).getByText("Frank Herbert")).toBeTruthy();
    expect(within(hero).getByText("75% left")).toBeTruthy();
    const resume = screen.getByRole("link", { name: "Continue reading" });
    expect(resume.getAttribute("href")).toContain("/reader/books/book1");
    expect(resume.getAttribute("href")).toContain("return=");
    expect(resume.querySelector("svg circle")).not.toBeNull();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  });

  it("opens on the most recently used audio item and resumes it at the saved position", async () => {
    const { view } = await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_000_000 }],
        listening: [AUDIO],
        watching: [{ ...VIDEO, progress: { ...VIDEO.progress, updated_at: 1_700_000_100 } }],
        recent: [],
        libraries: [],
      }),
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Merlin: Call of the Wyllt" })).toBeTruthy();
    const hero = document.querySelector<HTMLElement>("[data-detail-header]")!;
    expect(within(hero).getByText("Myths and Legends")).toBeTruthy();
    expect(within(hero).getByText("45 min left")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /Resume at 15:00/ }));
    const audio = view.container.querySelector("audio")!;
    expect(audio.getAttribute("src")).toContain("/stream/ep1");
    Object.defineProperty(audio, "duration", { configurable: true, value: 3600 });
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(900);
  });

  it("opens on the most recently used video and resumes it in the player route", async () => {
    await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_000_000 }],
        listening: [AUDIO],
        watching: [{ ...VIDEO, progress: { position_seconds: 1200, duration_seconds: 2700, updated_at: 1_700_000_500 } }],
        recent: [],
        libraries: [],
      }),
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Winter Grammar" })).toBeTruthy();
    const hero = document.querySelector<HTMLElement>("[data-detail-header]")!;
    expect(within(hero).getByText("S1E4 · The Unsaid")).toBeTruthy();
    expect(within(hero).getByText("25 min left")).toBeTruthy();
    expect(hero.querySelector('[data-detail-backdrop="image"]')).not.toBeNull();
    expect(hero.querySelector("[data-detail-backdrop-image]")?.getAttribute("src")).toBe("/backdrop/wg.jpg");

    fireEvent.click(screen.getByRole("button", { name: /Resume at 20:00/ }));
    expect(await screen.findByText("Play route tv/ep9")).toBeTruthy();
  });

  it("falls back to the blurred poster backdrop on a watching hero with no landscape artwork, and shows the same time left as its card", async () => {
    const watching = {
      ...VIDEO,
      id: "ep-no-backdrop",
      backdrop_url: "",
      artwork_url: "/art/only-poster.jpg",
      progress: { position_seconds: 1550, duration_seconds: 1600, updated_at: 1_700_000_900 },
    };
    await renderDiscover(
      fetchFor({
        reading: [],
        listening: [],
        watching: [watching],
        recent: [],
        libraries: [],
      }),
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Winter Grammar" })).toBeTruthy();
    const hero = document.querySelector<HTMLElement>("[data-detail-header]")!;
    expect(hero.querySelector('[data-detail-backdrop="poster"]')).not.toBeNull();
    expect(hero.querySelector("[data-detail-backdrop-poster]")?.getAttribute("src")).toBe("/art/only-poster.jpg");
    expect(hero.querySelector("[data-detail-backdrop-image]")).toBeNull();
    expect(within(hero).getByText("<1 min left")).toBeTruthy();

    const rail = await screen.findByRole("list", { name: "Continue watching" });
    expect(within(rail).getByText("<1 min left")).toBeTruthy();
  });
});

describe("Discover progress rows", () => {
  it("combines all three sources into one newest-first wide Pick up row when they carry last-used times", async () => {
    await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_000_000 }],
        listening: [AUDIO],
        watching: [VIDEO],
        recent: [],
        libraries: [],
      }),
    );

    const rail = await screen.findByRole("list", { name: "Pick up where you left off" });
    expect(screen.getByRole("heading", { level: 2, name: "Pick up where you left off" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Continue reading" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Continue listening" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Continue watching" })).toBeNull();
    expect(rail.getAttribute("data-variant")).toBe("wide");

    const cards = within(rail).getAllByRole("button");
    expect(cards).toHaveLength(3);
    // Audio (newest), video, then the book.
    expect(cards[0]?.textContent).toContain("Merlin: Call of the Wyllt");
    expect(cards[1]?.textContent).toContain("Winter Grammar");
    expect(cards[2]?.textContent).toContain("Dune");
    for (const card of cards) {
      expect(card.querySelector("[data-artwork-ratio]")?.getAttribute("data-artwork-ratio")).toBe("16x9");
    }
  });

  it("keeps the separate rows when one source has no last-used time", async () => {
    await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_000_000 }],
        listening: [{ ...AUDIO, progress: { position_seconds: 900, duration_seconds: 3600 } }],
        watching: [VIDEO],
        recent: [],
        libraries: [],
      }),
    );

    expect(await screen.findByRole("heading", { level: 2, name: "Continue reading" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Continue listening" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Continue watching" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Pick up where you left off" })).toBeNull();
  });

  it("hides every empty row and never prints a Nothing in progress line", async () => {
    await renderDiscover(
      fetchFor({ reading: [], listening: [], watching: [], recent: [RECENT], libraries: LIBRARIES }),
    );

    expect(await screen.findByRole("heading", { level: 2, name: "Recently added" })).toBeTruthy();
    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: "Continue reading" })).toBeNull();
      expect(screen.queryByRole("heading", { name: "Continue listening" })).toBeNull();
      expect(screen.queryByRole("heading", { name: "Continue watching" })).toBeNull();
      expect(screen.queryByRole("heading", { name: "Pick up where you left off" })).toBeNull();
      expect(screen.queryByText(/Nothing in progress|Nothing half-/)).toBeNull();
    });
    // No hero item: the page still owns exactly one h1 (the out-of-picture Discover title).
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);

    const recently = screen.getByRole("heading", { level: 2, name: "Recently added" });
    const browse = screen.getByRole("heading", { level: 2, name: "Browse libraries" });
    expect(recently.compareDocumentPosition(browse) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("links the Recently added heading itself to the library with a chevron", async () => {
    await renderDiscover(
      fetchFor({ reading: [], listening: [], watching: [], recent: [RECENT], libraries: LIBRARIES }),
    );

    const link = await screen.findByRole("link", { name: "Recently added" });
    expect(link.getAttribute("href")).toBe("/library");
    expect(link.querySelector("svg")).not.toBeNull();
    expect(screen.getByRole("heading", { level: 2, name: "Recently added" })).toBeTruthy();
  });

  it("starts with Browse libraries when nothing is in progress and nothing was added recently", async () => {
    await renderDiscover(
      fetchFor({ reading: [], listening: [], watching: [], recent: [], libraries: LIBRARIES }),
    );

    expect(await screen.findByRole("heading", { level: 2, name: "Browse libraries" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Recently added" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Continue reading" })).toBeNull();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  });

  it("shows one honest empty state with one action when the server has no content at all", async () => {
    await renderDiscover(fetchFor({ reading: [], listening: [], watching: [], recent: [], libraries: [] }));

    expect(
      await screen.findByText("Nothing here yet — add some media to a library and it will show up."),
    ).toBeTruthy();
    expect(screen.getAllByRole("button", { name: "Open the library" })).toHaveLength(1);
    expect(screen.queryByRole("heading", { name: "Browse libraries" })).toBeNull();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  });
});

describe("Discover failure isolation", () => {
  it("keeps the other rows when one progress request fails and offers Retry in that row", async () => {
    const { fetchSpy } = await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_000_000 }],
        listening: "fail",
        watching: [],
        recent: [RECENT],
        libraries: LIBRARIES,
      }),
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Dune" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Continue reading" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Continue listening" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Recently added" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Browse libraries" })).toBeTruthy();
    const retry = await screen.findByRole("button", { name: "Retry" });
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);

    retry.click();
    await waitFor(() => {
      const calls = fetchSpy.mock.calls.filter(([input]) => String(input).startsWith("/api/audio-progress"));
      expect(calls.length).toBeGreaterThanOrEqual(2);
    });
  });

  it("offers Retry in the Recently added row without blanking the rest of the page", async () => {
    await renderDiscover(
      fetchFor({
        reading: [{ ...READING, updated_at: 1_700_000_000_000 }],
        listening: [],
        watching: [],
        recent: "fail",
        libraries: LIBRARIES,
      }),
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Dune" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Continue reading" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Browse libraries" })).toBeTruthy();
    expect(await screen.findByRole("heading", { level: 2, name: "Recently added" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Recently added" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
  });

  it("offers Retry in Browse libraries when the library list fails", async () => {
    await renderDiscover(
      fetchFor({
        reading: [],
        listening: [],
        watching: [],
        recent: [RECENT],
        libraries: "fail",
      }),
    );

    expect(await screen.findByRole("heading", { level: 2, name: "Browse libraries" })).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Retry" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Recently added" })).toBeTruthy();
  });
});
