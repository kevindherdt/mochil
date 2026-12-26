// features/library/useShelfScrollMemory.ts — returning from a detail screen to the same shelf must land at the
// same scroll position with the loaded pages still on screen. The shell's <main> persists across routes, but a
// short detail page clamps its scrollTop to zero, so the shelf's own position has to be remembered and restored.
//
// Saved continuously from the scroller's own scroll events (so the last position is known before the detail page
// renders), keyed by the full library URL. Restore waits for the cached page DOM to be tall enough — if the
// initial paint is shorter than the saved offset, it retries as the list's DOM changes until layout can honour it.
import { useLayoutEffect, useRef } from "react";

const shelfScrollPositions = new Map<string, number>();

function shelfScrollElement(): HTMLElement | null {
  const main = document.querySelector("main");
  if (main instanceof HTMLElement) return main;
  const scrolling = document.scrollingElement;
  if (scrolling instanceof HTMLElement) return scrolling;
  return document.documentElement;
}

export function useShelfScrollMemory(key: string): void {
  const mountKeyRef = useRef(key);
  const restoredRef = useRef(false);

  useLayoutEffect(() => {
    if (restoredRef.current) return;
    const root = shelfScrollElement();
    if (root === null) {
      restoredRef.current = true;
      return;
    }
    const saved = shelfScrollPositions.get(mountKeyRef.current);
    if (saved === undefined || saved <= 0) {
      restoredRef.current = true;
      return;
    }

    let cancelled = false;
    let mutations: MutationObserver | undefined;
    const tryRestore = () => {
      if (cancelled || restoredRef.current) return;
      root.scrollTop = saved;
      const max = root.scrollHeight - root.clientHeight;
      if (Math.abs(root.scrollTop - saved) <= 1 || max >= saved) {
        restoredRef.current = true;
        mutations?.disconnect();
      }
    };
    tryRestore();
    if (!restoredRef.current) {
      mutations = new MutationObserver(tryRestore);
      mutations.observe(root, { childList: true, subtree: true });
    }
    return () => {
      cancelled = true;
      mutations?.disconnect();
    };
  }, []);

  useLayoutEffect(() => {
    const root = shelfScrollElement();
    if (root === null) return;
    const onScroll = () => {
      if (!restoredRef.current) return;
      shelfScrollPositions.set(key, root.scrollTop);
    };
    root.addEventListener("scroll", onScroll, { passive: true });
    return () => root.removeEventListener("scroll", onScroll);
  }, [key]);
}
