// tests/ui/auto-load-more.test.tsx — the shared paged-shelf footer: sentinel-driven next-page loading, blocked
// while loading, one more page when the sentinel stays in view, a stopped Retry state on failure, and the old
// Show more button as the fallback when IntersectionObserver is unavailable.
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AutoLoadMore } from "../../src/ui/AutoLoadMore";

class FakeIntersectionObserver {
  static instances: FakeIntersectionObserver[] = [];
  readonly root: Element | Document | null;
  readonly rootMargin: string;
  readonly thresholds: readonly number[];
  targets = new Set<Element>();
  private readonly callback: IntersectionObserverCallback;

  constructor(callback: IntersectionObserverCallback, options: IntersectionObserverInit = {}) {
    this.callback = callback;
    this.root = options.root ?? null;
    this.rootMargin = options.rootMargin ?? "0px";
    const threshold = options.threshold ?? 0;
    this.thresholds = Array.isArray(threshold) ? threshold : [threshold];
    FakeIntersectionObserver.instances.push(this);
  }

  observe(target: Element): void {
    this.targets.add(target);
  }

  unobserve(target: Element): void {
    this.targets.delete(target);
  }

  disconnect(): void {
    this.targets.clear();
  }

  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }

  trigger(isIntersecting: boolean): void {
    const target = [...this.targets][0];
    if (target === undefined) throw new Error("FakeIntersectionObserver has no observed target");
    const entry = { isIntersecting, target } as unknown as IntersectionObserverEntry;
    this.callback([entry], this as unknown as IntersectionObserver);
  }
}

function installObserver(): void {
  FakeIntersectionObserver.instances = [];
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
}

function observer(): FakeIntersectionObserver {
  const instance = FakeIntersectionObserver.instances[0];
  if (instance === undefined) throw new Error("no IntersectionObserver was created");
  return instance;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("AutoLoadMore", () => {
  it("does not render a Show more button when IntersectionObserver exists", () => {
    installObserver();
    render(<AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={() => {}} />);
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
  });

  it("calls loadMore once when the sentinel enters view and not again while the page is loading", () => {
    installObserver();
    const loadMore = vi.fn();
    const { rerender } = render(
      <AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={loadMore} />,
    );
    act(() => observer().trigger(true));
    expect(loadMore).toHaveBeenCalledTimes(1);

    rerender(<AutoLoadMore hasMore isLoadingMore isError={false} onLoadMore={loadMore} />);
    act(() => observer().trigger(true));
    act(() => observer().trigger(false));
    act(() => observer().trigger(true));
    expect(loadMore).toHaveBeenCalledTimes(1);
  });

  it("requests the next page when the sentinel stays in view after a page lands", () => {
    installObserver();
    const loadMore = vi.fn();
    const { rerender } = render(
      <AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={loadMore} />,
    );
    act(() => observer().trigger(true));
    expect(loadMore).toHaveBeenCalledTimes(1);

    rerender(<AutoLoadMore hasMore isLoadingMore isError={false} onLoadMore={loadMore} />);
    expect(loadMore).toHaveBeenCalledTimes(1);
    rerender(<AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={loadMore} />);
    expect(loadMore).toHaveBeenCalledTimes(2);
  });

  it("stops auto-loading on a failed page and offers Retry", () => {
    installObserver();
    const loadMore = vi.fn();
    const { rerender } = render(
      <AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={loadMore} />,
    );
    act(() => observer().trigger(true));
    expect(loadMore).toHaveBeenCalledTimes(1);

    rerender(<AutoLoadMore hasMore isLoadingMore isError={false} onLoadMore={loadMore} />);
    rerender(<AutoLoadMore hasMore isLoadingMore={false} isError onLoadMore={loadMore} />);
    expect(loadMore).toHaveBeenCalledTimes(1);
    act(() => observer().trigger(true));
    expect(loadMore).toHaveBeenCalledTimes(1);

    expect(screen.getByText("Couldn't load more.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Retry loading more" }));
    expect(loadMore).toHaveBeenCalledTimes(2);
  });

  it("requests nothing when hasMore is false", () => {
    installObserver();
    const loadMore = vi.fn();
    render(<AutoLoadMore hasMore={false} isLoadingMore={false} isError={false} onLoadMore={loadMore} />);
    act(() => observer().trigger(true));
    expect(loadMore).not.toHaveBeenCalled();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });

  it("shows a polite, stable loading row while the next page is loading", () => {
    installObserver();
    render(<AutoLoadMore hasMore isLoadingMore isError={false} onLoadMore={() => {}} />);
    const status = screen.getByRole("status");
    expect(status.getAttribute("aria-live")).toBe("polite");
    expect(status.textContent).toContain("Loading more");
  });

  it("falls back to the Show more button when IntersectionObserver is missing", () => {
    vi.stubGlobal("IntersectionObserver", undefined);
    const loadMore = vi.fn();
    const { rerender } = render(
      <AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={loadMore} />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    expect(loadMore).toHaveBeenCalledTimes(1);

    rerender(<AutoLoadMore hasMore isLoadingMore isError={false} onLoadMore={loadMore} />);
    const loading = screen.getByRole("button", { name: "Loading…" });
    expect((loading as HTMLButtonElement).disabled).toBe(true);
  });

  it("observes the scrolling main element with roughly a viewport and a half of bottom margin", () => {
    installObserver();
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(800);
    const { container } = render(
      <main style={{ overflowY: "auto" }}>
        <AutoLoadMore hasMore isLoadingMore={false} isError={false} onLoadMore={() => {}} />
      </main>,
    );
    const main = container.querySelector("main") as HTMLElement;
    const instance = observer();
    expect(instance.root).toBe(main);
    expect(instance.rootMargin).toBe("0px 0px 1200px 0px");
  });
});
