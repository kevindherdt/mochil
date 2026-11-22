// app/router.tsx — code-based TanStack Router config (plan §5.1 names the full route list for Phase 2; this is
// the shell skeleton Phase 1 needs: the five dock/sidebar places as stub screens inside AppShell, plus the
// gallery as a separate, unwrapped route — it's a dev tool, not a real app screen, so it never shows the dock).
import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
  Link,
  Outlet,
} from "@tanstack/react-router";
import { AppShell } from "../shell/AppShell";
import { MiniPlayer } from "../features/player/MiniPlayer";
import { GalleryPage } from "../gallery/GalleryPage";
import { AboutScreen } from "../features/about/screens/AboutScreen";
import { LoginScreen } from "../features/auth/screens/LoginScreen";
import { LibraryScreen } from "../features/library/screens/LibraryScreen";
import { BookDetailScreen } from "../features/library/screens/BookDetailScreen";
import { VideoDetailScreen } from "../features/library/screens/VideoDetailScreen";
import { ShowDetailScreen } from "../features/library/screens/ShowDetailScreen";
import { AudioDetailScreen } from "../features/library/screens/AudioDetailScreen";
import { DiscoverScreen } from "../features/discover/screens/DiscoverScreen";
import { StubScreen } from "./StubScreen";

const rootRoute = createRootRoute({
  component: () => <Outlet />,
});

/** A pathless layout route (plan §3: AppShell is the only place that positions chrome) — every real screen is a
    child of this, so it always renders inside the dock/sidebar shell; /__gallery deliberately is not. */
const shellLayoutRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "shell",
  component: () => (
    <AppShell player={<MiniPlayer />}>
      <Outlet />
    </AppShell>
  ),
});

const homeRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/",
  // Plan §5.1: "/" is always a library shelf, never its own screen — redirecting (rather than duplicating the
  // same stub at two paths) is also what makes Dock/Sidebar's active-place check correct on first load: without
  // this, "/" matched no `place.to`, so Library never highlighted when it was the one thing on screen.
  beforeLoad: () => {
    throw redirect({ to: "/library" });
  },
});

const libraryRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/library",
  component: LibraryScreen,
});

// Detail screens — a card opening nowhere was the reported bug this slice fixes. One route per data source
// (books/videos/shows/audio), matching api/mediaDetail.ts's split, not per shelf kind: a movie and an episode
// are both `/library/video/...`, because both are single rows from `/api/videos`.
const bookDetailRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/library/book/$libraryId/$bookId",
  component: BookDetailScreen,
});

const videoDetailRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/library/video/$libraryId/$itemId",
  component: VideoDetailScreen,
});

const showDetailRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/library/show/$libraryId/$itemId",
  component: ShowDetailScreen,
});

const audioDetailRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/library/audio/$libraryId/$itemId",
  component: AudioDetailScreen,
});

const discoverRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/discover",
  component: DiscoverScreen,
});

const lyanaRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/lyana",
  component: () => <StubScreen title="Lyana AI" />,
});

const notesRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/notes",
  component: () => <StubScreen title="Notes" />,
});

/** `/settings` is a layout route (just `<Outlet/>`) with its own index child — without this, visiting
    `/settings/about` rendered the parent's own stub text and never reached `<AboutScreen>` at all: a route with
    a `component` that doesn't render `<Outlet/>` can't have its children show up, ever. Caught by actually
    navigating to the real URL on the dev box rather than trusting the route tree compiled. */
const settingsRoute = createRoute({
  getParentRoute: () => shellLayoutRoute,
  path: "/settings",
  component: () => <Outlet />,
});

const settingsIndexRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/",
  component: () => (
    <StubScreen title="Settings">
      <Link to="/settings/about">About</Link>
    </StubScreen>
  ),
});

const settingsAboutRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/about",
  component: AboutScreen,
});

const galleryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/__gallery",
  component: GalleryPage,
});

/** Deliberately outside shellLayoutRoute (plan: a signed-out visitor has no dock/sidebar to show) — a sibling
    of /__gallery, not a child of the authenticated shell. */
const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: LoginScreen,
});

const routeTree = rootRoute.addChildren([
  shellLayoutRoute.addChildren([
    homeRoute,
    libraryRoute,
    bookDetailRoute,
    videoDetailRoute,
    showDetailRoute,
    audioDetailRoute,
    discoverRoute,
    lyanaRoute,
    notesRoute,
    settingsRoute.addChildren([settingsIndexRoute, settingsAboutRoute]),
  ]),
  galleryRoute,
  loginRoute,
]);

export const router = createRouter({
  routeTree,
  // Vite's base (vite.config.ts `base: "/next/"`) only rewrites asset URLs, not the pathname the router sees —
  // without this, every real navigation to e.g. /next/__gallery 404s inside the router even though the HTML
  // and its assets loaded fine (verified: curl'd the page and both assets as 200, the app still rendered "Not
  // Found" until this was added, which is what proved the bug was the router's basepath, not the server).
  basepath: "/next",
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
