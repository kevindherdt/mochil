// tests/library/library-scroll-restore.test.tsx — opening a book and going Back must return to the shelf at the
// same scroll position with the pages already loaded (the next page must not be dropped or re-fetched).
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
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { BookDetailScreen } from "../../src/features/library/screens/BookDetailScreen";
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

function ShellMain() {
  return (
    <main style={{ overflowY: "auto", height: 600 }}>
      <Outlet />
    </main>
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  FakeIntersectionObserver.instances = [];
  window.localStorage.clear();
});

describe("library scroll restoration", () => {
  it("returns to the same scroll position with the loaded page after opening a book and going Back", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
    const fetchSpy = vi.fn((input: RequestInfo | URL) => {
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
      if (url.pathname === "/api/books/books/b0") {
        return Promise.resolve(json({ ...book("b0", "Book 0"), read_url: "/reader/books/b0" }));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    });
    vi.stubGlobal("fetch", fetchSpy);

    const root = createRootRoute({ component: ShellMain });
    const library = createRoute({ getParentRoute: () => root, path: "/library", component: LibraryScreen });
    const detail = createRoute({
      getParentRoute: () => root,
      path: "/library/book/$libraryId/$bookId",
      component: BookDetailScreen,
    });
    const router = createRouter({
      routeTree: root.addChildren([library, detail]),
      history: createMemoryHistory({ initialEntries: ["/library?lib=books"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Book 0")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    act(() => FakeIntersectionObserver.instances[0]?.trigger(true));
    expect(await screen.findByText("Book 2")).toBeTruthy();

    const main = container.querySelector("main") as HTMLElement;
    expect(main).not.toBeNull();
    main.scrollTop = 1200;
    fireEvent.scroll(main);

    fireEvent.click(screen.getByRole("button", { name: /Book 0/ }));
    expect(await screen.findByRole("heading", { level: 1, name: "Book 0" })).toBeTruthy();
    // A short detail page clamps the shell's scroll container to the top, as a real browser does.
    main.scrollTop = 0;
    fireEvent.scroll(main);

    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    expect(await screen.findByText("Book 2")).toBeTruthy();
    await waitFor(() => expect(main.scrollTop).toBe(1200));

    const pageCalls = fetchSpy.mock.calls.filter(([input]) => {
      const url = new URL(String(input), "http://localhost");
      return url.pathname === "/api/books" && url.searchParams.get("limit") !== "1";
    });
    expect(pageCalls).toHaveLength(2);
  });
});
