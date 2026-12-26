// tests/library/auto-load-more-shelves.test.tsx — every paged shelf (flat books, Series/Authors, MediaShelf and
// AudioGroupList) uses the shared AutoLoadMore footer: no Show more button when IntersectionObserver exists, the
// sentinel loads the next page, and a failed next page keeps loaded items and offers Retry instead of looping.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { PlayerProvider } from "../../src/features/player/PlayerContext";
import { LibraryScreen } from "../../src/features/library/screens/LibraryScreen";

class FakeIntersectionObserver {
  static instances: FakeIntersectionObserver[] = [];
  private readonly callback: IntersectionObserverCallback;
  targets = new Set<Element>();

  constructor(callback: IntersectionObserverCallback) {
    this.callback = callback;
    FakeIntersectionObserver.instances.push(this);
  }

  observe(target: Element): void {
    this.targets.add(target);
  }

  unobserve(target: Element): void {
    this.targets.delete(target);
  }

  disconnect(): void {
    this.targets.clear();
  }

  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }

  trigger(isIntersecting: boolean): void {
    const target = [...this.targets][0];
    if (target === undefined) throw new Error("FakeIntersectionObserver has no observed target");
    const entry = { isIntersecting, target } as unknown as IntersectionObserverEntry;
    this.callback([entry], this as unknown as IntersectionObserver);
  }
}

function observer(): FakeIntersectionObserver {
  const active = FakeIntersectionObserver.instances.filter((item) => item.targets.size > 0);
  const instance = active[active.length - 1];
  if (instance === undefined) throw new Error("no IntersectionObserver was created");
  return instance;
}

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function book(id: string, title: string) {
  return {
    id,
    title,
    authors: [`Author ${id}`],
    library_id: "books",
    library_kind: "books",
    format: "epub",
    cover_url: `/covers/${id}`,
  };
}

function series(name: string) {
  return { library_id: "books", library_name: "Books", name, count: 1, cover_url: "" };
}

function track(id: string, title: string) {
  return { id, title, artist: "Artist", stream_url: `/stream/${id}`, artwork_url: "" };
}

function album(index: number) {
  return { id: `album-${index}`, name: `Album ${index}`, subtitle: "Artist", count: 1 };
}

async function renderLibrary(
  url: string,
  fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
) {
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <main><Outlet /></main> });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryScreen });
  const router = createRouter({
    routeTree: root.addChildren([library]),
    history: createMemoryHistory({ initialEntries: [url] }),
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

function pagedRequests(fetchSpy: ReturnType<typeof vi.fn>, path: string) {
  return fetchSpy.mock.calls.filter(([input]) => {
    const requestUrl = new URL(String(input), "http://localhost");
    return requestUrl.pathname === path && requestUrl.searchParams.get("limit") !== "1";
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  FakeIntersectionObserver.instances = [];
  window.localStorage.clear();
});

describe("paged shelves auto-load", () => {
  it("loads the next flat book page when the sentinel enters view, with no Show more button", async () => {
    const { fetchSpy } = await renderLibrary("/library?lib=books", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "books", name: "Books", kind: "books", count: 3 }]));
      }
      if (url.pathname === "/api/books") {
        if (url.searchParams.get("limit") === "1") return Promise.resolve(json([], { "X-Total-Count": "3" }));
        if (url.searchParams.get("cursor") === "c1") {
          return Promise.resolve(json([book("b2", "Book 2")], { "X-Total-Count": "3" }));
        }
        return Promise.resolve(
          json([book("b0", "Book 0"), book("b1", "Book 1")], { "X-Total-Count": "3", "X-Next-Cursor": "c1" }),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Book 0")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    act(() => observer().trigger(true));
    expect(await screen.findByText("Book 2")).toBeTruthy();
    const pages = pagedRequests(fetchSpy, "/api/books");
    expect(pages).toHaveLength(2);
    expect(new URL(String(pages[1]?.[0]), "http://localhost").searchParams.get("cursor")).toBe("c1");
  });

  it("loads the next Series page when the sentinel enters view, with no Show more button", async () => {
    const { fetchSpy } = await renderLibrary("/library?lib=books&view=series", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "books", name: "Books", kind: "books", count: 2 }]));
      }
      if (url.pathname === "/api/series") {
        if (url.searchParams.get("cursor") === "g1") {
          return Promise.resolve(json([series("Series 1")], { "X-Total-Count": "2" }));
        }
        return Promise.resolve(json([series("Series 0")], { "X-Total-Count": "2", "X-Next-Cursor": "g1" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Series 0")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    act(() => observer().trigger(true));
    expect(await screen.findByText("Series 1")).toBeTruthy();
    const pages = pagedRequests(fetchSpy, "/api/series");
    expect(pages).toHaveLength(2);
    expect(new URL(String(pages[1]?.[0]), "http://localhost").searchParams.get("cursor")).toBe("g1");
  });

  it("loads the next MediaShelf page when the sentinel enters view, with no Show more button", async () => {
    const { fetchSpy } = await renderLibrary("/library?lib=music", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "music", name: "Music", kind: "music", count: 3 }]));
      }
      if (url.pathname === "/api/audio") {
        if (url.searchParams.get("cursor") === "a1") {
          return Promise.resolve(json([track("t2", "Track 2")], { "X-Total-Count": "3" }));
        }
        return Promise.resolve(
          json([track("t0", "Track 0"), track("t1", "Track 1")], {
            "X-Total-Count": "3",
            "X-Next-Cursor": "a1",
          }),
        );
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Track 0")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    act(() => observer().trigger(true));
    expect(await screen.findByText("Track 2")).toBeTruthy();
    const pages = pagedRequests(fetchSpy, "/api/audio");
    expect(pages).toHaveLength(2);
    expect(new URL(String(pages[1]?.[0]), "http://localhost").searchParams.get("cursor")).toBe("a1");
  });

  it("loads the next AudioGroupList page when the sentinel enters view, with no Show more button", async () => {
    const firstPage = Array.from({ length: 60 }, (_, index) => album(index));
    const { fetchSpy } = await renderLibrary("/library?lib=music&view=albums", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "music", name: "Music", kind: "music", count: 61 }]));
      }
      if (url.pathname === "/api/audio-groups") {
        if (url.searchParams.get("offset") === "60") return Promise.resolve(json([album(60)]));
        return Promise.resolve(json(firstPage));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Album 0")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    act(() => observer().trigger(true));
    expect(await screen.findByText("Album 60")).toBeTruthy();
    const pages = pagedRequests(fetchSpy, "/api/audio-groups");
    expect(pages).toHaveLength(2);
    expect(new URL(String(pages[1]?.[0]), "http://localhost").searchParams.get("offset")).toBe("60");
  });

  it("stops on a failed next page, keeps loaded books, and retries only on the Retry button", async () => {
    let pageTwoAttempts = 0;
    const { fetchSpy } = await renderLibrary("/library?lib=books", (input) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/libraries") {
        return Promise.resolve(json([{ id: "books", name: "Books", kind: "books", count: 2 }]));
      }
      if (url.pathname === "/api/books") {
        if (url.searchParams.get("limit") === "1") return Promise.resolve(json([], { "X-Total-Count": "2" }));
        if (url.searchParams.get("cursor") === "c1") {
          pageTwoAttempts += 1;
          if (pageTwoAttempts === 1) return Promise.resolve(new Response("boom", { status: 500 }));
          return Promise.resolve(json([book("b1", "Book 1")], { "X-Total-Count": "2" }));
        }
        return Promise.resolve(json([book("b0", "Book 0")], { "X-Total-Count": "2", "X-Next-Cursor": "c1" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });

    expect(await screen.findByText("Book 0")).toBeTruthy();
    act(() => observer().trigger(true));
    expect(await screen.findByText("Couldn't load more.")).toBeTruthy();
    expect(screen.getByText("Book 0")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    expect(pagedRequests(fetchSpy, "/api/books")).toHaveLength(2);

    // The sentinel is still in view; a failed page must not loop.
    act(() => observer().trigger(true));
    expect(pagedRequests(fetchSpy, "/api/books")).toHaveLength(2);

    fireEvent.click(screen.getByRole("button", { name: "Retry loading more" }));
    expect(await screen.findByText("Book 1")).toBeTruthy();
    expect(screen.queryByText("Couldn't load more.")).toBeNull();
    await waitFor(() => expect(pagedRequests(fetchSpy, "/api/books")).toHaveLength(3));
    expect(screen.getByText("Book 0")).toBeTruthy();
  });

  it("uses the shared AutoLoadMore component in all four paged shelf places", () => {
    const library = readFileSync(join(process.cwd(), "src/features/library/screens/LibraryScreen.tsx"), "utf8");
    const mediaShelf = readFileSync(join(process.cwd(), "src/features/library/MediaShelf.tsx"), "utf8");
    const audioGroups = readFileSync(join(process.cwd(), "src/features/library/AudioGroupList.tsx"), "utf8");
    expect(library.match(/<AutoLoadMore\b/g)).toHaveLength(2);
    expect(mediaShelf).toContain("<AutoLoadMore");
    expect(audioGroups).toContain("<AutoLoadMore");
    expect(library).not.toContain("Show more");
    expect(mediaShelf).not.toContain("Show more");
    expect(audioGroups).not.toContain("Show more");
  });
});
