import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { Sidebar } from "../../src/shell/Sidebar";

function json(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

function Shell() {
  return (
    <>
      <Sidebar />
      <Outlet />
    </>
  );
}

async function renderSidebar(url: string, libraries: unknown[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const requestUrl = new URL(String(input), "http://localhost");
      if (requestUrl.pathname === "/api/libraries") return Promise.resolve(json(libraries));
      if (requestUrl.pathname === "/api/modules") {
        return Promise.resolve(json([{ id: "editor", name: "Editor", description: null, enabled: true, default_on: null, kinds: null }]));
      }
      return Promise.resolve(new Response("not found", { status: 404 }));
    }),
  );
  const root = createRootRoute({ component: Shell });
  const library = createRoute({ getParentRoute: () => root, path: "/library" });
  const router = createRouter({
    routeTree: root.addChildren([library]),
    history: createMemoryHistory({ initialEntries: [url] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

function param(link: HTMLElement, name: string): string | null {
  const href = link.getAttribute("href");
  return href === null ? null : new URL(href, "http://localhost").searchParams.get(name);
}

function libParam(link: HTMLElement): string | null {
  return param(link, "lib");
}

function connParam(link: HTMLElement): string | null {
  return param(link, "conn");
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Sidebar shelves", () => {
  it("draws one row per Jellyfin connection instead of one per view", async () => {
    const connectionId = "connection-0000000001";
    const moviesId = `jellyfin-srv:${connectionId}:view-movies`;
    const tvId = `jellyfin-srv:${connectionId}:view-tv`;
    await renderSidebar("/library", [
      { id: "books", name: "Books", kind: "books", count: 4 },
      { id: moviesId, name: "Movies", kind: "movies", count: 3, jellyfin_connection_id: connectionId, jellyfin_connection_name: "AIOStreams" },
      { id: tvId, name: "TV", kind: "tv", count: 2, jellyfin_connection_id: connectionId, jellyfin_connection_name: "AIOStreams" },
    ]);

    const connectionLinks = await screen.findAllByRole("link", { name: /AIOStreams/ });
    expect(connectionLinks).toHaveLength(1);
    expect(connectionLinks[0]?.textContent).toContain("5");
    // A connection row opens its hub, not its first view.
    expect(connParam(connectionLinks[0]!)).toBe(connectionId);
    expect(libParam(connectionLinks[0]!)).toBeNull();

    expect(screen.queryByRole("link", { name: /Movies/ })).toBeNull();
    expect(screen.queryByRole("link", { name: /TV/ })).toBeNull();

    const books = screen.getByRole("link", { name: /Books/ });
    expect(books.textContent).toContain("4");
    expect(libParam(books)).toBe("books");
    expect(connParam(books)).toBeNull();
  });

  it("marks the connection row active for the hub AND for any of its view catalogs", async () => {
    const connectionId = "connection-0000000001";
    const moviesId = `jellyfin-srv:${connectionId}:view-movies`;
    const tvId = `jellyfin-srv:${connectionId}:view-tv`;
    const libraries = [
      { id: "books", name: "Books", kind: "books", count: 4 },
      { id: moviesId, name: "Movies", kind: "movies", count: 3, jellyfin_connection_id: connectionId, jellyfin_connection_name: "AIOStreams" },
      { id: tvId, name: "TV", kind: "tv", count: 2, jellyfin_connection_id: connectionId, jellyfin_connection_name: "AIOStreams" },
    ];
    await renderSidebar(`/library?conn=${encodeURIComponent(connectionId)}`, libraries);

    const hubConnection = await screen.findByRole("link", { name: /AIOStreams/ });
    expect(hubConnection.getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: /Books/ }).getAttribute("aria-current")).toBeNull();

    cleanup();
    await renderSidebar(`/library?lib=${encodeURIComponent(tvId)}`, libraries);

    const catalogConnection = await screen.findByRole("link", { name: /AIOStreams/ });
    expect(catalogConnection.getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: /Books/ }).getAttribute("aria-current")).toBeNull();
  });

  it("keeps plain libraries as one row each", async () => {
    await renderSidebar("/library", [
      { id: "books", name: "Books", kind: "books", count: 4 },
      { id: "music", name: "Music", kind: "music", count: 10 },
    ]);

    const books = await screen.findByRole("link", { name: /Books/ });
    const music = screen.getByRole("link", { name: /Music/ });
    expect(libParam(books)).toBe("books");
    expect(libParam(music)).toBe("music");
    expect(books.textContent).toContain("4");
    expect(music.textContent).toContain("10");
  });

  it("lists Discover before Library and keeps Editor as a desktop place", async () => {
    await renderSidebar("/library", []);
    await screen.findByRole("link", { name: "Editor" });
    const links = screen.getAllByRole("link");
    const labels = links.map((link) => link.textContent);
    expect(labels[0]).toBe("Mochil");
    expect(labels.slice(1, 4)).toEqual(["Discover", "Library", "Editor"]);
  });
});
