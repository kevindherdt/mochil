// app/router.tsx — code-based TanStack Router config (plan §5.1 names the full route list for Phase 2; this is
// the two routes Phase 1 needs: the gallery, and a placeholder root so the shell has something to render).
import { createRootRoute, createRoute, createRouter, Outlet } from "@tanstack/react-router";
import { GalleryPage } from "../gallery/GalleryPage";

const rootRoute = createRootRoute({
  component: () => <Outlet />,
});

const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: () => <div style={{ padding: "var(--space-24)" }}>Mochil — Phase 1 scaffold. See /__gallery.</div>,
});

const galleryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/__gallery",
  component: GalleryPage,
});

const routeTree = rootRoute.addChildren([homeRoute, galleryRoute]);

export const router = createRouter({ routeTree });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
