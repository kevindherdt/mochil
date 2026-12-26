// tests/library/collections-view.test.tsx — collections draw the shared artwork cards and media rows, and opening
// one lists its books with the shared book card (progress/finished included), not a custom box.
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
import { CollectionBooks, CollectionsList } from "../../src/features/library/CollectionsView";

const json = (body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json", ...headers } });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("CollectionsList", () => {
  it("draws collection covers through the shared group card and list row in both layouts", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        expect(url).toContain("/api/collections?library=books");
        return json([
          { id: "c1", name: "Favourites", count: 3, covers: ["/c1.jpg", "/c2.jpg"], rule: { tag: "favourite" } },
          { id: "c2", name: "To read", count: 1, covers: [], rule: null },
        ]);
      }),
    );
    const opened: string[] = [];
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { rerender } = render(
      <QueryClientProvider client={client}>
        <CollectionsList libraryId="books" layout="grid" onOpen={(id) => opened.push(id)} />
      </QueryClientProvider>,
    );

    const card = await screen.findByRole("button", { name: /Favourites/ });
    expect(card.querySelector("[data-artwork-image]")?.getAttribute("src")).toBe("/c1.jpg");
    expect(screen.getByText("3 books · smart")).toBeTruthy();
    expect(screen.getByRole("button", { name: /To read/ })).toBeTruthy();
    fireEvent.click(card);
    expect(opened).toEqual(["c1"]);

    rerender(
      <QueryClientProvider client={client}>
        <CollectionsList libraryId="books" layout="list" onOpen={(id) => opened.push(id)} />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("1 book")).toBeTruthy();
    const row = screen.getByRole("button", { name: /Favourites/ });
    expect(row.closest('[role="list"]')).not.toBeNull();
    expect(row.querySelector("[data-artwork-image]")).toBeNull();
  });
});

describe("CollectionBooks", () => {
  it("renders books with the shared book card, carries reading progress and opens the book route", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (!url.startsWith("/api/collections/c1/books")) return new Response("not found", { status: 404 });
        return json(
          [
            {
              id: "b1",
              library_id: "books",
              library_kind: "books",
              title: "Dune",
              authors: ["Frank Herbert"],
              series: "Dune",
              series_index: 1,
              cover_url: "/dune.jpg",
              reading_progress: { fraction: 0.42, finished: false },
            },
            {
              id: "b2",
              library_id: "books",
              title: "Done",
              authors: [],
              cover_url: "",
              reading_progress: { fraction: 1, finished: true },
            },
          ],
          { "X-Total-Count": "2" },
        );
      }),
    );

    function CollectionPage() {
      return <CollectionBooks collectionId="c1" layout="grid" name="Favourites" onBack={() => {}} />;
    }
    const root = createRootRoute({ component: () => <Outlet /> });
    const collection = createRoute({ getParentRoute: () => root, path: "/library", component: CollectionPage });
    const book = createRoute({
      getParentRoute: () => root,
      path: "/library/book/$libraryId/$bookId",
      component: () => <p>Book detail</p>,
    });
    const router = createRouter({
      routeTree: root.addChildren([collection, book]),
      history: createMemoryHistory({ initialEntries: ["/library"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );

    const card = await screen.findByRole("button", { name: /Dune/ });
    expect(card.textContent).toContain("Frank Herbert");
    expect(card.querySelector("[data-artwork-image]")?.getAttribute("src")).toBe("/dune.jpg");
    expect(card.querySelector("[data-progress]")?.getAttribute("aria-valuenow")).toBe("42");
    const finished = screen.getByRole("button", { name: /Done/ });
    expect(finished.querySelector("[aria-label=\"Finished\"]")).not.toBeNull();
    fireEvent.click(card);
    await waitFor(() => expect(router.state.location.pathname).toBe("/library/book/books/b1"));
  });

  it("renders the book list through the shared media rows", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => json([{ id: "b1", library_id: "books", title: "Dune", authors: ["Frank Herbert"], cover_url: "/dune.jpg" }], { "X-Total-Count": "1" })),
    );
    const root = createRootRoute({ component: () => <Outlet /> });
    const collection = createRoute({
      getParentRoute: () => root,
      path: "/library",
      component: () => <CollectionBooks collectionId="c1" layout="list" name="Favourites" onBack={() => {}} />,
    });
    const router = createRouter({
      routeTree: root.addChildren([collection]),
      history: createMemoryHistory({ initialEntries: ["/library"] }),
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );

    const row = await screen.findByRole("button", { name: /Dune/ });
    expect(row.closest('[role="list"]')).not.toBeNull();
    expect(row.querySelector("[data-progress]")).toBeNull();
  });
});
