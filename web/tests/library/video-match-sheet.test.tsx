import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { VideoMatchSheet } from "../../src/features/library/VideoMatchSheet";

function json(body: unknown) {
  return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("VideoMatchSheet remove confirmation", () => {
  it("asks for a worded confirmation before clearing a match and allows cancelling", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = new URL(String(input), "http://localhost");
        if (url.pathname.startsWith("/api/video-metadata-search/")) return Promise.resolve(json({ results: [] }));
        if (url.pathname === "/api/video-metadata/lib/item") {
          return Promise.resolve(json({ metadata: { title: "Dune", year: 2021, provider_id: "603" } }));
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      }),
    );
    const onClear = vi.fn(async () => {});
    const onClose = vi.fn();
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <VideoMatchSheet
          libraryId="lib"
          itemId="item"
          show={undefined}
          initialQuery="Dune"
          onSave={async () => {}}
          onClear={onClear}
          onClose={onClose}
        />
      </QueryClientProvider>,
    );

    fireEvent.click(await screen.findByRole("button", { name: "Remove this match" }));
    // The first tap only asks; nothing is cleared until the worded Remove confirmation.
    expect(onClear).not.toHaveBeenCalled();
    expect(screen.getByText(/Remove this match\?/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClear).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Remove this match" })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Remove this match" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(onClear).toHaveBeenCalledTimes(1));
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
