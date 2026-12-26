import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Rail } from "../../src/ui/Rail";

function setMatchMedia(matches: boolean | undefined) {
  const value =
    matches === undefined
      ? undefined
      : vi.fn((query: string) => ({
          matches,
          media: query,
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        }));
  Object.defineProperty(window, "matchMedia", { configurable: true, writable: true, value });
}

function setGeometry(
  rail: HTMLElement,
  { clientWidth = 500, scrollWidth = 500, scrollLeft = 0 }: { clientWidth?: number; scrollWidth?: number; scrollLeft?: number } = {},
) {
  Object.defineProperty(rail, "clientWidth", { configurable: true, value: clientWidth });
  Object.defineProperty(rail, "scrollWidth", { configurable: true, value: scrollWidth });
  Object.defineProperty(rail, "scrollLeft", { configurable: true, writable: true, value: scrollLeft });
}

function renderShelf() {
  const view = render(
    <Rail label="Shelf">
      <div>One</div>
      <div>Two</div>
    </Rail>,
  );
  const rail = screen.getByRole("list", { name: "Shelf" });
  return { ...view, rail };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  setMatchMedia(undefined);
});

describe("Rail", () => {
  it("shows previous and next only in directions that can scroll and scrolls the row", () => {
    setMatchMedia(true);
    const { rail } = renderShelf();
    setGeometry(rail, { clientWidth: 500, scrollWidth: 1200, scrollLeft: 0 });
    fireEvent.scroll(rail);

    // Start: only more to the right.
    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    expect(screen.getByRole("button", { name: "Next" })).toBeTruthy();

    const scrollBy = vi.fn();
    Object.defineProperty(rail, "scrollBy", { configurable: true, value: scrollBy });
    fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(scrollBy).toHaveBeenLastCalledWith({ left: 400 });

    // Middle: both directions.
    rail.scrollLeft = 400;
    fireEvent.scroll(rail);
    expect(screen.getByRole("button", { name: "Previous" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Next" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Previous" }));
    expect(scrollBy).toHaveBeenLastCalledWith({ left: -400 });

    // End: only back to the start.
    rail.scrollLeft = 700;
    fireEvent.scroll(rail);
    expect(screen.getByRole("button", { name: "Previous" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
  });

  it("hides both arrows when everything fits and updates them on resize and when items load", () => {
    setMatchMedia(true);
    const { rerender } = render(
      <Rail label="Shelf">
        <div>One</div>
      </Rail>,
    );
    const rail = screen.getByRole("list", { name: "Shelf" });
    setGeometry(rail, { clientWidth: 500, scrollWidth: 500, scrollLeft: 0 });
    act(() => {
      window.dispatchEvent(new Event("resize"));
    });
    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();

    // A late-loaded item makes the row wider than the viewport.
    setGeometry(rail, { clientWidth: 500, scrollWidth: 1200, scrollLeft: 0 });
    rerender(
      <Rail label="Shelf">
        <div>One</div>
        <div>Two</div>
      </Rail>,
    );
    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    expect(screen.getByRole("button", { name: "Next" })).toBeTruthy();

    // Resizing wider until it fits removes the remaining arrow.
    setGeometry(rail, { clientWidth: 1200, scrollWidth: 1200, scrollLeft: 0 });
    act(() => {
      window.dispatchEvent(new Event("resize"));
    });
    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
  });

  it("moves keyboard focus to the remaining arrow (or the rail) when an arrow disappears", () => {
    setMatchMedia(true);
    const { rail } = renderShelf();
    setGeometry(rail, { clientWidth: 500, scrollWidth: 1200, scrollLeft: 0 });
    fireEvent.scroll(rail);

    const next = screen.getByRole("button", { name: "Next" });
    next.focus();
    expect(document.activeElement).toBe(next);

    // Scrolling to the end hides Next; focus must land on Previous instead of falling to document.body.
    rail.scrollLeft = 700;
    fireEvent.scroll(rail);
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
    const previous = screen.getByRole("button", { name: "Previous" });
    expect(document.activeElement).toBe(previous);

    // If a resize makes the row fit, both arrows go and focus stays on the rail itself.
    setGeometry(rail, { clientWidth: 1200, scrollWidth: 1200, scrollLeft: 0 });
    act(() => {
      window.dispatchEvent(new Event("resize"));
    });
    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
    expect(document.activeElement).toBe(rail);
  });

  it("hides the controls on touch devices", () => {
    setMatchMedia(false);
    const { rail } = renderShelf();
    setGeometry(rail, { clientWidth: 500, scrollWidth: 1200, scrollLeft: 0 });
    fireEvent.scroll(rail);
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
  });

  it("marks the wide variant for 16:9 cards", () => {
    render(
      <Rail label="Continue watching" variant="wide">
        <div>One</div>
      </Rail>,
    );
    expect(screen.getByRole("list", { name: "Continue watching" }).getAttribute("data-variant")).toBe("wide");
  });
});
