import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { Dock } from "../../src/shell/Dock";
import { navPlaces } from "../../src/shell/places";

function renderDock(url: string, hermes = false) {
  const root = createRootRoute({ component: () => <><Dock hermes={hermes} /><Outlet /></> });
  const routes = ["/discover", "/library", "/editor", "/ai", "/notes", "/settings"].map((path) =>
    createRoute({ getParentRoute: () => root, path }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [url] }),
  });
  render(<RouterProvider router={router} />);
}

afterEach(cleanup);

describe("Dock", () => {
  it("puts Discover first, then Library, and keeps Editor off the phone dock", async () => {
    renderDock("/discover");
    const nav = await screen.findByRole("navigation", { name: "Primary" });
    const links = within(nav).getAllByRole("link");
    expect(links.map((link) => link.textContent)).toEqual(["Discover", "Library", "Notes", "Settings"]);
    expect(within(nav).queryByRole("link", { name: "Editor" })).toBeNull();
    expect(within(nav).queryByRole("link", { name: "AI" })).toBeNull();
  });

  it("keeps icon and label per place, marks the active place, and draws 22px glyphs", async () => {
    renderDock("/library");
    const nav = await screen.findByRole("navigation", { name: "Primary" });
    const links = within(nav).getAllByRole("link");
    const discover = links[0]!;
    const library = links[1]!;
    expect(discover.textContent).toBe("Discover");
    expect(library.textContent).toBe("Library");
    expect(library.getAttribute("aria-current")).toBe("page");
    expect(discover.getAttribute("aria-current")).toBeNull();
    expect(library.className).toMatch(/active/);
    const svg = library.querySelector("svg");
    expect(svg?.getAttribute("width")).toBe("22");
    expect(svg?.getAttribute("height")).toBe("22");
  });

  it("shares the place order with the sidebar", () => {
    expect(navPlaces({ hermes: true, editor: true }).map((place) => place.id)).toEqual([
      "discover",
      "library",
      "editor",
      "hermes",
      "notes",
      "settings",
    ]);
    expect(navPlaces({ hermes: true }).map((place) => place.id)).toEqual([
      "discover",
      "library",
      "hermes",
      "notes",
      "settings",
    ]);
  });
});
