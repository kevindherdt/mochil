import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PlayerProvider } from "../../src/features/player/PlayerContext";
import { MediaShelf } from "../../src/features/library/MediaShelf";

const mocks = vi.hoisted(() => ({
  items: [{ id: "t1", title: "Track One", subtitle: "Artist One", coverUrl: "", streamUrl: "/stream/1" }],
}));

vi.mock("../../src/features/library/useShelfMedia", () => ({
  useShelfMedia: () => ({
    query: { data: mocks.items, isLoading: false, isError: false },
    hasMore: false,
    loadMore: () => {},
    isLoadingMore: false,
  }),
}));
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));

afterEach(cleanup);

// One shelf is one kind, so every card would carry the same glyph: the glyph belongs only to mixed rows
// (Discover's cross-library rails), not to a single-kind shelf.
describe("kind glyph on a single-kind shelf", () => {
  it("is omitted from MediaShelf cards", () => {
    const { container } = render(
      <PlayerProvider>
        <MediaShelf libraryId="music" source="audio" card="music" q="" layout="grid" noun="tracks" />
      </PlayerProvider>,
    );
    expect(container.querySelectorAll("[data-artwork-fallback]").length).toBeGreaterThan(0);
    expect(container.querySelector("[data-kind-glyph]")).toBeNull();
  });
});
