// shell/places.ts — the dock's/sidebar's five places (ui-overhaul-plan.md: "Dock. Five places, icon over label,
// flat, no top border"), read verbatim from the legacy internal/web/static/dock.js's PLACES table so Phase 2's
// real routes land on names and an order Kevin already knows, not a redesign. Lyana is conditional there too:
// without the module the dock/sidebar stay four places and never advertise something that isn't there.
import type { IconName } from "../ui/icons";

export interface NavPlace {
  id: "library" | "discover" | "editor" | "hermes" | "notes" | "settings";
  label: string;
  to: string;
  icon: IconName;
}

const PLACES: NavPlace[] = [
  // Discover first, then Library (Kevin, 24 Dec 2026): the approved direction opens the app on what to watch or
  // read next, not on a shelf list. Every other place keeps the order Kevin already knows.
  { id: "discover", label: "Discover", to: "/discover", icon: "discover" },
  { id: "library", label: "Library", to: "/library", icon: "library" },
  { id: "editor", label: "Editor", to: "/editor", icon: "editor" },
  { id: "hermes", label: "AI", to: "/ai", icon: "assistant" },
  { id: "notes", label: "Notes", to: "/notes", icon: "note" },
  { id: "settings", label: "Settings", to: "/settings", icon: "settings" },
];

/**
 * Mirrors dockPlaces({ hermes }) from the legacy dock.js — Lyana only shows once the module/a chat page exists.
 *
 * The editor is a desktop place: it is a spreadsheet with resizable columns and a keyboard cursor, and it is not usable
 * on a phone. So it joins the sidebar and not the dock, and the caller says which it is rendering.
 */
export function navPlaces({ hermes = false, editor = false }: { hermes?: boolean; editor?: boolean } = {}): NavPlace[] {
  return PLACES.filter((place) => {
    if (place.id === "hermes") return hermes;
    if (place.id === "editor") return editor;
    return true;
  });
}

/**
 * Which one sidebar row is "you are here" — at most one place or one shelf, never both. Kevin: "sidebar should only
 * highlight one item at once". On the library screen itself the shelf is the more precise answer, so it wins and the
 * Library place stays quiet; inside the library (a book, a show) no shelf is on screen any more, so the place takes
 * over. Without a known shelf (list still loading, stale `lib`) the place is the fallback, so the library screen is
 * never left with nothing marked.
 */
export function sidebarHighlight(
  pathname: string,
  places: NavPlace[],
  shelfIds: string[],
  activeShelf: string | undefined,
): { place?: NavPlace["id"]; shelf?: string } {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, "") : pathname;
  const onShelfScreen = path === "/" || path === "/library";
  if (onShelfScreen && activeShelf !== undefined && shelfIds.includes(activeShelf)) return { shelf: activeShelf };
  if (path === "/") return { place: "library" };
  const place = places.find((candidate) => path === candidate.to || path.startsWith(`${candidate.to}/`));
  return place === undefined ? {} : { place: place.id };
}
