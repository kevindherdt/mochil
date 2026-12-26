// tests/library/connection-hub.test.tsx — the connection hub's redesigned contract: the shared display title,
// favourites first as artwork cards, then Movies / Shows / Files as clear destination groups, with history pushes
// so the browser's Back returns to the hub.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";
import { HeaderSlotContext } from "../../src/shell/headerSlot";
import { ConnectionHub } from "../../src/features/library/ConnectionHub";
import type { LibraryInfo } from "../../src/features/library/api/libraries";
import { shelfGroups, type ShelfGroup } from "../../src/features/library/useLibraries";

function view(connectionId: string, slug: string, name: string, kind: string, count: number, extra: Partial<LibraryInfo> = {}): LibraryInfo {
  return {
    id: `jellyfin-srv:${connectionId}:${slug}`,
    name,
    kind,
    count,
    jellyfin_connection_id: connectionId,
    jellyfin_connection_name: "AIOStreams",
    ...extra,
  };
}

function renderHub(group: ShelfGroup, groups: ShelfGroup[] = [group]) {
  function HubPage() {
    const [slot, setSlot] = useState<HTMLDivElement | null>(null);
    return (
      <HeaderSlotContext.Provider value={slot}>
        <div ref={setSlot} />
        <ConnectionHub group={group} groups={groups} />
      </HeaderSlotContext.Provider>
    );
  }
  const root = createRootRoute({ component: () => <Outlet /> });
  const library = createRoute({ getParentRoute: () => root, path: "/library", component: HubPage });
  const router = createRouter({
    routeTree: root.addChildren([library]),
    history: createMemoryHistory({ initialEntries: [`/library?conn=${encodeURIComponent(group.jellyfinConnectionId ?? "c")}`] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("ConnectionHub", () => {
  it("draws the shared display title, favourites as artwork cards, then Movies and Shows as clear groups", async () => {
    const connectionId = "connection-0000000010";
    const favoriteMovies = view(connectionId, "favorite-movies", "Favorite movies", "movies", 9, { jellyfin_favorite: true });
    const favoriteShows = view(connectionId, "favorite-shows", "Favorite shows", "tv", 8, { jellyfin_favorite: true });
    const popular = view(connectionId, "popular-movies", "Popular", "movies", 3);
    const topShows = view(connectionId, "top-shows", "Top Shows", "tv", 2);
    const torbox = view(connectionId, "torbox", "TorBox", "tv", 4, { jellyfin_inferred_kind: true });
    const group = shelfGroups([favoriteMovies, favoriteShows, popular, topShows, torbox])[0];
    expect(group).toBeDefined();

    const { router } = renderHub(group!);
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 2 }).map((heading) => heading.textContent)).toEqual([
      "Favorites",
      "Movies",
      "Shows",
      "Files",
    ]);

    // Favourites are artwork cards, not boxed destination rows: the button owns the cover/fallback panel and the
    // count shows as its second line while the accessible name stays just the title.
    const favoriteCard = screen.getByRole("button", { name: "Favorite movies" });
    expect(favoriteCard.querySelector("[data-artwork-fallback]")?.getAttribute("data-title")).toBe("Favorite movies");
    expect(within(favoriteCard).getByText("9")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Favorite shows" }).querySelector("[data-artwork-fallback]")).not.toBeNull();

    // Movies and Shows stay clear groups of shared destination rows, with counts in the row.
    const moviesRow = screen.getByRole("button", { name: "Popular" });
    expect(within(moviesRow).getByText("3")).toBeTruthy();
    expect(moviesRow.querySelector("svg")).not.toBeNull();
    expect(within(screen.getByRole("button", { name: "Top Shows" })).getByText("2")).toBeTruthy();

    fireEvent.click(favoriteCard);
    await waitFor(() => expect((router.state.location.search as { lib?: string }).lib).toBe(favoriteMovies.id));

    fireEvent.click(moviesRow);
    await waitFor(() => expect((router.state.location.search as { lib?: string }).lib).toBe(popular.id));
  });

  it("offers the phone shelf switcher as a title-attached icon menu", async () => {
    const connectionId = "connection-0000000011";
    const books: LibraryInfo = { id: "books", name: "Books", kind: "books", count: 2 };
    const movies = view(connectionId, "popular-movies", "Popular", "movies", 3);
    const groups = shelfGroups([books, movies]);
    const group = groups.find((candidate) => candidate.jellyfinConnectionId === connectionId);
    expect(group).toBeDefined();

    const { router } = renderHub(group!, groups);
    await screen.findByRole("heading", { level: 1, name: "AIOStreams" });
    fireEvent.click(screen.getByRole("button", { name: "Switch shelf" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: /Books/ }));
    await waitFor(() => expect((router.state.location.search as { lib?: string }).lib).toBe("books"));
  });

  it("shows the shared empty state when a connection has no catalogs", async () => {
    const group: ShelfGroup = {
      key: "jellyfin-connection:empty",
      libraryId: "empty",
      label: "AIOStreams",
      kind: "movies",
      libraries: [],
      count: 0,
      jellyfinConnectionId: "empty",
    };
    renderHub(group);
    expect(await screen.findByRole("heading", { level: 1, name: "AIOStreams" })).toBeTruthy();
    expect(screen.getByText("No catalogs on this connection yet.")).toBeTruthy();
    expect(screen.queryAllByRole("heading", { level: 2 })).toHaveLength(0);
  });
});
