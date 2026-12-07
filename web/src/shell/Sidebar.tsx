// Sidebar — the desktop nav's places, vertical (plan §4.1), plus the shelves.
//
// Two groups, one "you are here" grammar. The places (Library · Discover · Editor · AI · Notes · Settings) come from
// shell/places.ts, shared with Dock so the two can never drift. Below them, a **Shelves** group lists every library
// this server has: a library is a place, not a filter, and the library screen used to restate the whole set as a pill
// row inside the content area (docs/ui-shelf-navigation.md §1-2.1). The set is variable-length, so the group is the
// only part of the column that scrolls — the places stay put at every window height.
import { Link, useRouterState, useSearch } from "@tanstack/react-router";
import { navPlaces, sidebarHighlight } from "./places";
import { SidebarLink } from "./SidebarLink";
import { useEditorEnabled } from "../lib/useModules";
import { useLibraries, browsableShelves, activeShelfId } from "../features/library/useLibraries";
import { libraryIcon } from "../features/library/kinds";
import { CatMark } from "../ui/CatMark";
import styles from "./Sidebar.module.css";

export function Sidebar({ hermes = false }: { hermes?: boolean }) {
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const editorEnabled = useEditorEnabled();
  const librariesQuery = useLibraries();
  const search = useSearch({ strict: false }) as { lib?: string };
  const shelves = browsableShelves(librariesQuery.data);
  const places = navPlaces({ hermes, editor: editorEnabled });
  // One row is "here", never two: the shelf on the library screen itself, the Library place anywhere inside it (the
  // same `lib` stays in the URL when you open a book, and the nav must not claim a shelf you have left).
  const highlight = sidebarHighlight(
    pathname,
    places,
    shelves.map((library) => library.id),
    activeShelfId(librariesQuery.data, search.lib),
  );

  return (
    <nav className={styles.sidebar} aria-label="Primary">
      {/* Brand. The plan's sidebar spec is explicit — a hairline divider, "brand, then Library · Discover …" — and
          the markup started straight at the nav items, so the desktop chrome opened on a floating row of icons with
          nothing anchoring the column. It is a link home, which is also the one affordance a desktop nav is
          expected to have and did not: there was no way back to the library from the sidebar itself. */}
      <Link to="/" className={styles.brand}>
        {/* The brand mark is Mochi herself — a fluffy cat head, inline so it inherits `currentColor` and therefore
            the active palette. It was a 🐴 emoji here, which the OS rendered in its own colour so it could not
            follow the theme at all; the app is named after a white British shorthair, so a horse was doubly wrong. */}
        <span className={styles.brandMark} aria-hidden="true">
          <CatMark />
        </span>
        <span className={styles.brandName}>Mochil</span>
      </Link>
      <div className={styles.divider} role="presentation" />
      {places.map((place) => {
        const Icon = place.icon;
        const active = highlight.place === place.id;
        return (
          <SidebarLink key={place.id} to={place.to} active={active} className={styles.place} activeClassName={styles.active}>
            <Icon size={20} />
            <span>{place.label}</span>
          </SidebarLink>
        );
      })}

      {/* Shelves. Rendered only once the real list has arrived: an empty heading over a loading spinner is chrome
          pretending to know something. A server with no libraries (or a failed call) simply has no shelf group. */}
      {shelves.length > 0 && (
        <>
          <div className={styles.divider} role="presentation" />
          <p className={styles.groupLabel} id="sidebar-shelves">
            Shelves
          </p>
          <div className={styles.shelves} role="group" aria-labelledby="sidebar-shelves">
            {shelves.map((library) => {
              const Icon = libraryIcon(library.kind, library.id);
              const active = highlight.shelf === library.id;
              return (
                // The count is inside the link's own text, so a screen reader announces "Audiobooks, 410" rather than
                // a number with no owner; `aria-current` (set by SidebarLink from `active`) makes "here" non-visual.
                <SidebarLink
                  key={library.id}
                  to="/library"
                  search={{ lib: library.id }}
                  active={active}
                  className={`${styles.shelf} ${styles.place}`}
                  activeClassName={styles.active}
                >
                  <Icon size={18} />
                  <span className={styles.placeLabel}>{library.name}</span>
                  {/* Thousands separated: this library's Music shelf is 1388 items and the unseparated form reads as
                      a single five-digit number rather than 1,388. `toLocaleString` follows the browser's locale, and
                      `tabular-nums` keeps the digit columns lined up down the group. */}
                  <span className={styles.count}>{library.count.toLocaleString()}</span>
                </SidebarLink>
              );
            })}
          </div>
        </>
      )}
    </nav>
  );
}
