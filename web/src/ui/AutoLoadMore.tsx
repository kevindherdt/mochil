// AutoLoadMore — the one way every paged shelf loads its next page as the reader nears the end (Kevin, 24 Dec
// 2026: "instead of clicking load more I want the library to be able to load more automatically by itself").
//
// This deliberately replaces the earlier "Show more" button / no-infinite-scroll rule. A sentinel at the end of
// the shelf is watched by an IntersectionObserver rooted on the element that really scrolls (`<main>` in both
// shells, not the window), with a margin of about one and a half viewports so the next page is normally there
// before the reader reaches the bottom.
//
// Requests are driven by state transitions, never by "still intersecting": entering view asks for the next page
// once, loading blocks further asks, and finishing a page asks again if the sentinel is still in view (a tall
// screen or a short page). A failed page stops auto-loading, keeps the loaded items on screen and offers Retry.
// Without IntersectionObserver the old Show more button is the fallback.
import { useEffect, useRef, useState } from "react";
import { Button } from "./Button";
import { IconButton } from "./IconButton";
import { Text } from "./Text";
import styles from "./AutoLoadMore.module.css";

export interface AutoLoadMoreProps {
  hasMore: boolean;
  isLoadingMore: boolean;
  /** True when fetching the *next* page failed; the already-loaded items stay on screen. */
  isError: boolean;
  onLoadMore: () => void;
}

/** The element that actually scrolls the shelf: `<main>` in both the phone and desktop shells. Finding it from
 *  the sentinel keeps this correct if a future shell changes the scroller. */
function scrollingRootFor(target: HTMLElement): Element | null {
  for (let node = target.parentElement; node !== null; node = node.parentElement) {
    const overflowY = window.getComputedStyle(node).overflowY;
    if (overflowY === "auto" || overflowY === "scroll" || overflowY === "overlay") return node;
  }
  return target.closest("main");
}

/** Re-check geometry before an automatic load: after a page appends, the sentinel can move out of the root
 *  before the observer's asynchronous false notification arrives. In a real layout that must stop the next ask;
 *  under jsdom (no layout, `clientHeight === 0`) the observer's own state is the only truth, so trust it. */
function sentinelInRange(target: HTMLElement): boolean {
  const root = scrollingRootFor(target);
  const viewportHeight = root instanceof Element ? root.clientHeight : document.documentElement.clientHeight;
  if (viewportHeight <= 0) return true;
  const margin = Math.round(viewportHeight * 1.5);
  const rootRect = root instanceof Element ? root.getBoundingClientRect() : null;
  const top = rootRect?.top ?? 0;
  const bottom = rootRect?.bottom ?? viewportHeight;
  const rect = target.getBoundingClientRect();
  return rect.top <= bottom + margin && rect.bottom >= top - margin;
}

export function AutoLoadMore({ hasMore, isLoadingMore, isError, onLoadMore }: AutoLoadMoreProps) {
  const canObserve = typeof IntersectionObserver !== "undefined";
  const sentinelRef = useRef<HTMLSpanElement | null>(null);
  const [inView, setInView] = useState(false);
  // Transitions of the three facts that can start a page: sentinel visibility, the end of a load, and a shelf
  // gaining a next page. Only a transition asks, so a re-render never fetches the same page twice.
  const previous = useRef({ inView: false, loading: isLoadingMore, hasMore });

  useEffect(() => {
    if (!canObserve) return;
    const target = sentinelRef.current;
    if (target === null) return;
    const root = scrollingRootFor(target);
    const viewport = root instanceof Element ? root.clientHeight : document.documentElement.clientHeight;
    const margin = Math.max(0, Math.round(viewport * 1.5));
    const observer = new IntersectionObserver(
      (entries) => {
        const entry = entries[entries.length - 1];
        if (entry !== undefined) setInView(entry.isIntersecting);
      },
      { root: root ?? null, rootMargin: `0px 0px ${margin}px 0px`, threshold: 0 },
    );
    observer.observe(target);
    return () => observer.disconnect();
  }, [canObserve]);

  // One request per transition: entering view, a page landing while the sentinel stayed in view, or the shelf
  // gaining a next page while the sentinel is already in range. An error blocks automatic asks until Retry.
  useEffect(() => {
    const was = previous.current;
    previous.current = { inView, loading: isLoadingMore, hasMore };
    if (!canObserve || !hasMore || isLoadingMore || isError || !inView) return;
    if (was.inView && !was.loading && was.hasMore) return;
    const target = sentinelRef.current;
    if (target === null || !sentinelInRange(target)) return;
    onLoadMore();
  }, [canObserve, hasMore, isLoadingMore, isError, inView, onLoadMore]);

  if (!canObserve) {
    if (!hasMore && !isError) return null;
    return (
      <div className={styles.footer}>
        {isError && !isLoadingMore ? (
          <div className={styles.error} role="status" aria-live="polite">
            <Text size="13" tone="error">Couldn't load more.</Text>
            <IconButton icon="retry" label="Retry loading more" tooltip="Retry" variant="filled" onClick={onLoadMore} />
          </div>
        ) : (
          <Button variant="secondary" onClick={onLoadMore} disabled={isLoadingMore}>
            {isLoadingMore ? "Loading…" : "Show more"}
          </Button>
        )}
      </div>
    );
  }

  const active = hasMore || isLoadingMore || isError;
  return (
    <div className={active ? styles.footer : styles.track}>
      <span ref={sentinelRef} className={styles.sentinel} aria-hidden="true" />
      {isError && !isLoadingMore ? (
        <div className={styles.error} role="status" aria-live="polite">
          <Text size="13" tone="error">Couldn't load more.</Text>
          <IconButton icon="retry" label="Retry loading more" tooltip="Retry" variant="filled" onClick={onLoadMore} />
        </div>
      ) : isLoadingMore ? (
        <div className={styles.progress} role="status" aria-live="polite">
          <Text size="13" muted>Loading more…</Text>
        </div>
      ) : null}
    </div>
  );
}
