// Sidebar — the desktop nav's places, vertical (plan §4.1), plus the shelves.
//
// Two groups, one "you are here" grammar. The places (Discover · Library · Editor · AI · Notes · Settings) come from
// shell/places.ts, shared with Dock so the two can never drift. Below them, a **Shelves** group lists every library
// this server has: a library is a place, not a filter, and the library screen used to restate the whole set as a pill
// row inside the content area (docs/ui-shelf-navigation.md §1-2.1). The set is variable-length, so the group is the
// only part of the column that scrolls — the places stay put at every window height.
import { Link, useRouterState, useSearch } from "@tanstack/react-router";
import { navPlaces, sidebarHighlight } from "./places";
import { SidebarLink } from "./SidebarLink";
import { useEditorEnabled } from "../lib/useModules";
import { useLibraries, shelfGroups, shelfGroupForLibrary, activeShelfId } from "../features/library/useLibraries";
import { libraryIcon } from "../features/library/kinds";
import { CatMark } from "../ui/CatMark";
import { Icon } from "../ui/icons";
import styles from "./Sidebar.module.css";

export function Sidebar({ hermes = false }: { hermes?: boolean }) {
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const editorEnabled = useEditorEnabled();
  const librariesQuery = useLibraries();
  const search = useSearch({ strict: false }) as { lib?: string; conn?: string };
  // One row per shelf, except Jellyfin views from the same server connection, which collapse into one row.
  const shelves = shelfGroups(librariesQuery.data);
  const places = navPlaces({ hermes, editor: editorEnabled });
  const activeShelf = activeShelfId(librariesQuery.data, search.lib);
  // A connection row is active both on its hub (`?conn=`) and while any of its catalogs is open (`?lib=`); the
  // hub's conn wins over the default-shelf fallback so `?conn=` never lights a plain shelf instead.
  const activeGroup =
    search.conn !== undefined
      ? shelves.find((group) => group.jellyfinConnectionId === search.conn)
      : shelfGroupForLibrary(shelves, activeShelf);
  // One row is "here", never two: the shelf on the library screen itself, the Library place anywhere inside it (the
  // same `lib` stays in the URL when you open a book, and the nav must not claim a shelf you have left).
  const highlight = sidebarHighlight(
    pathname,
    places,
    shelves.map((group) => group.key),
    activeGroup?.key,
  );

  return (
    <nav className={styles.sidebar} aria-label="Primary">
      {/* Brand. The approved direction sets it in the display face and drops the hairline dividers: the column is
          one quiet surface, not a stack of boxed sections. It is a link home, which is also the one affordance a
          desktop nav is expected to have and did not: there was no way back to the library from the sidebar itself. */}
      <Link to="/" className={styles.brand}>
        {/* The brand mark is Mochi herself — a fluffy cat head, inline so it inherits `currentColor` and therefore
            the active palette. It was a 🐴 emoji here, which the OS rendered in its own colour so it could not
            follow the theme at all; the app is named after a white British shorthair, so a horse was doubly wrong. */}
        <span className={styles.brandMark} aria-hidden="true">
          <CatMark />
        </span>
        <span className={styles.brandName}>Mochil</span>
      </Link>
      {places.map((place) => {
        const active = highlight.place === place.id;
        return (
          <SidebarLink key={place.id} to={place.to} active={active} className={styles.place} activeClassName={styles.active}>
            <Icon name={place.icon} size="control" />
            <span>{place.label}</span>
          </SidebarLink>
        );
      })}

      {/* Shelves. Rendered only once the real list has arrived: an empty heading over a loading spinner is chrome
          pretending to know something. A server with no libraries (or a failed call) simply has no shelf group. */}
      {shelves.length > 0 && (
        <>
          <p className={styles.groupLabel} id="sidebar-shelves">
            Shelves
          </p>
          <div className={styles.shelves} role="group" aria-labelledby="sidebar-shelves">
            {shelves.map((group) => {
              // A Jellyfin connection group always carries the video glyph, whichever kind its first view is.
              const icon = group.jellyfinConnectionId !== undefined ? "video" : libraryIcon(group.kind, group.libraryId);
              const active = highlight.shelf === group.key;
              return (
                // The count is inside the link's own text, so a screen reader announces "Audiobooks, 410" rather than
                // a number with no owner; `aria-current` (set by SidebarLink from `active`) makes "here" non-visual.
                <SidebarLink
                  key={group.key}
                  to="/library"
                  search={
                    group.jellyfinConnectionId !== undefined
                      ? { conn: group.jellyfinConnectionId }
                      : { lib: group.libraryId }
                  }
                  active={active}
                  className={styles.place}
                  activeClassName={styles.active}
                >
                  <Icon name={icon} size="control" />
                  <span className={styles.placeLabel}>{group.label}</span>
                  {/* Thousands separated: this library's Music shelf is 1388 items and the unseparated form reads as
                      a single five-digit number rather than 1,388. `toLocaleString` follows the browser's locale, and
                      `tabular-nums` keeps the digit columns lined up down the group. */}
                  <span className={styles.count}>{group.count.toLocaleString()}</span>
                </SidebarLink>
              );
            })}
          </div>
        </>
      )}
    </nav>
  );
}
