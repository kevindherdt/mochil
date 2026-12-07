import { afterEach, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { SidebarLink } from "../../src/shell/SidebarLink";

afterEach(cleanup);

// TanStack's <Link> stamps aria-current="page" on every link whose route matches, after our props are merged, so on
// /library?lib=music both "Library" and the Music shelf were announced as the current page while only Music was
// painted. The sidebar's own highlight is the one authority on "here".
async function renderAt(url: string) {
  const root = createRootRoute({
    component: () => (
      <nav>
        <SidebarLink to="/library" active={false} className="place" activeClassName="lit">
          Library
        </SidebarLink>
        <SidebarLink to="/library" search={{ lib: "music" }} active className="place" activeClassName="lit">
          Music
        </SidebarLink>
      </nav>
    ),
  });
  const library = createRoute({ getParentRoute: () => root, path: "/library" });
  const router = createRouter({ routeTree: root.addChildren([library]), history: createMemoryHistory({ initialEntries: [url] }) });
  render(<RouterProvider router={router} />);
  await screen.findByText("Music");
}

it("marks only the row the sidebar says is here, whatever the router matches", async () => {
  await renderAt("/library?lib=music");
  const library = screen.getByRole("link", { name: "Library" });
  const music = screen.getByRole("link", { name: "Music" });
  expect(library.getAttribute("aria-current")).toBeNull();
  expect(library.className).toBe("place");
  expect(music.getAttribute("aria-current")).toBe("page");
  expect(music.className).toBe("place lit");
});

it("still links where the router would", async () => {
  await renderAt("/library?lib=music");
  expect(screen.getByRole("link", { name: "Music" }).getAttribute("href")).toBe("/library?lib=music");
});
