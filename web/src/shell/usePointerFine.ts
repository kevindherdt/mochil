// L1 (docs/rewrite-plan.md §4.2) reserves matchMedia for shell/. Rail asks this hook whether the device has a
// mouse-like fine hover pointer, so previous/next controls appear only where a mouse can use them and touch
// devices keep the swipe/peek row clean. MediaCard asks it too: the artwork's hover scale must run only on
// devices that really hover, so a tap on a touch screen does not leave the tapped card enlarged. A missing
// matchMedia (jsdom, a very old browser) reads as touch.
import { useSyncExternalStore } from "react";

const QUERY = "(hover: hover) and (pointer: fine)";

// One MediaQueryList and one native change listener shared by every caller, rather than one per card in a long
// grid. The matchMedia function identity is part of the cache, so a test replacing window.matchMedia sees the swap.
let cachedMatchMedia: typeof window.matchMedia | undefined;
let cachedMedia: MediaQueryList | null = null;
const listeners = new Set<() => void>();

function currentMedia(): MediaQueryList | null {
  const matchMedia = typeof window.matchMedia === "function" ? window.matchMedia : undefined;
  if (matchMedia !== cachedMatchMedia) {
    cachedMatchMedia = matchMedia;
    cachedMedia = matchMedia === undefined ? null : matchMedia(QUERY);
  }
  return cachedMedia;
}

function notify(): void {
  for (const listener of listeners) listener();
}

function subscribe(callback: () => void): () => void {
  const media = currentMedia();
  if (media === null) return () => {};
  if (listeners.size === 0) media.addEventListener("change", notify);
  listeners.add(callback);
  return () => {
    listeners.delete(callback);
    if (listeners.size === 0) media.removeEventListener("change", notify);
  };
}

function getSnapshot(): boolean {
  return currentMedia()?.matches ?? false;
}

export function usePointerFine(): boolean {
  return useSyncExternalStore(subscribe, getSnapshot, () => false);
}
