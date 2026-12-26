// Rail — a horizontally scrolling shelf, laid out with the same column ladder as MediaGrid.
//
// The width is derived from the container, using MediaGrid's breakpoints and column gaps minus one gutter step
// (the peek). That keeps a rail card within about 10% of a grid card at every width while guaranteeing the row
// overflows by the peek. TWO elements, not one: `.frame` is the container query's subject and `.rail` is the
// scroller; `tests/ui/rail-ladder.test.ts` asserts that split and the shared ladder.
//
// `variant="wide"` sizes children as 16:9 cards (~250px phones, ~300px desktop) — Continue watching and
// Continue listening use it.
//
// Previous/next controls render only when the device reports a mouse-like fine pointer; the hook lives in shell/
// because L1 reserves matchMedia for shell/. Each arrow is shown only when it can actually scroll (previous when
// scrolled away from the start, next when more remains; neither when the row fits), updated on scroll, resize and
// content changes. If a focused arrow disappears its focus moves to the other arrow (or the rail), never to the
// page body. They sit centred on the artwork, not on the whole card with its text.
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { IconButton } from "./IconButton";
import { usePointerFine } from "../shell/usePointerFine";
import styles from "./Rail.module.css";

export interface RailProps {
  children: ReactNode;
  /** Accessible name for the row, since a rail usually sits under a visible heading that isn't part of it. */
  label: string;
  /** `wide` reserves 16:9 card widths (~250px phone / 300px desktop) instead of the poster ladder. */
  variant?: "default" | "wide";
}

interface EdgeState {
  canPrev: boolean;
  canNext: boolean;
}

export function Rail({ children, label, variant = "default" }: RailProps) {
  const railRef = useRef<HTMLDivElement>(null);
  const prevRef = useRef<HTMLButtonElement>(null);
  const nextRef = useRef<HTMLButtonElement>(null);
  const finePointer = usePointerFine();
  const [edges, setEdges] = useState<EdgeState>({ canPrev: false, canNext: false });
  const edgesRef = useRef<EdgeState>(edges);
  const pendingFocusRef = useRef<"prev" | "next" | "rail" | null>(null);

  const update = useCallback(() => {
    const rail = railRef.current;
    if (rail === null) return;
    const maxScroll = Math.max(0, rail.scrollWidth - rail.clientWidth);
    const fits = maxScroll <= 1;
    const next: EdgeState = {
      canPrev: !fits && rail.scrollLeft > 1,
      canNext: !fits && maxScroll - rail.scrollLeft > 1,
    };
    const prev = edgesRef.current;
    if (prev.canPrev === next.canPrev && prev.canNext === next.canNext) return;

    // A focused arrow is about to unmount; remember where focus should land before React removes it.
    const active = document.activeElement;
    if (prev.canNext && !next.canNext && active === nextRef.current) {
      pendingFocusRef.current = next.canPrev ? "prev" : "rail";
    } else if (prev.canPrev && !next.canPrev && active === prevRef.current) {
      pendingFocusRef.current = next.canNext ? "next" : "rail";
    }

    edgesRef.current = next;
    setEdges(next);
  }, []);

  function scroll(direction: -1 | 1): void {
    const rail = railRef.current;
    if (rail === null) return;
    const amount = Math.max(rail.clientWidth * 0.8, 240);
    if (typeof rail.scrollBy === "function") rail.scrollBy({ left: direction * amount });
    else rail.scrollLeft += direction * amount;
    update();
  }

  useLayoutEffect(() => {
    update();
  }, [children, update]);

  useLayoutEffect(() => {
    const target = pendingFocusRef.current;
    if (target === null) return;
    pendingFocusRef.current = null;
    const element =
      target === "prev" ? prevRef.current : target === "next" ? nextRef.current : railRef.current;
    (element ?? railRef.current)?.focus();
  }, [edges]);

  useEffect(() => {
    const rail = railRef.current;
    if (rail === null) return;
    update();
    rail.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);
    const resizeObserver =
      typeof ResizeObserver !== "undefined" ? new ResizeObserver(() => update()) : undefined;
    resizeObserver?.observe(rail);
    const mutationObserver =
      typeof MutationObserver !== "undefined" ? new MutationObserver(() => update()) : undefined;
    mutationObserver?.observe(rail, { childList: true, subtree: true });
    return () => {
      rail.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
      resizeObserver?.disconnect();
      mutationObserver?.disconnect();
    };
  }, [update]);

  return (
    <div className={variant === "wide" ? `${styles.frame} ${styles.wide}` : styles.frame}>
      <div
        className={styles.rail}
        role="list"
        aria-label={label}
        data-variant={variant}
        ref={railRef}
        tabIndex={-1}
      >
        {children}
      </div>
      {finePointer && edges.canPrev && (
        <IconButton
          ref={prevRef}
          icon="previous"
          label="Previous"
          className={`${styles.control} ${styles.prev}`}
          onClick={() => scroll(-1)}
        />
      )}
      {finePointer && edges.canNext && (
        <IconButton
          ref={nextRef}
          icon="next"
          label="Next"
          className={`${styles.control} ${styles.next}`}
          onClick={() => scroll(1)}
        />
      )}
    </div>
  );
}
