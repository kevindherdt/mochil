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
import { MetadataReviewScreen } from "../../src/features/settings/screens/MetadataReviewScreen";

async function renderReview(fetchImpl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>) {
  const fetchSpy = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchSpy);
  const root = createRootRoute({ component: () => <Outlet /> });
  const route = createRoute({
    getParentRoute: () => root,
    path: "/settings/metadata/review",
    component: MetadataReviewScreen,
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/settings/metadata/review"] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { fetchSpy };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("MetadataReviewScreen", () => {
  it("shows the library-list error with Retry instead of a forever skeleton", async () => {
    const { fetchSpy } = await renderReview(() => Promise.resolve(new Response("boom", { status: 500 })));

    expect(await screen.findByText("Something went wrong.")).toBeTruthy();
    const retry = screen.getByRole("button", { name: "Retry" });
    const callsBefore = fetchSpy.mock.calls.length;
    fireEvent.click(retry);
    await waitFor(() => expect(fetchSpy.mock.calls.length).toBeGreaterThan(callsBefore));
  });
});
