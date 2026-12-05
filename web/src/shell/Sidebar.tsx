// Sidebar — the desktop nav's five places, vertical (plan §4.1). Same places/order as Dock — the two must never
// drift, so both read navPlaces() from the same shell/places.ts rather than keeping their own lists.
import { Link, useRouterState } from "@tanstack/react-router";
import { navPlaces } from "./places";
import { useEditorEnabled } from "../lib/useModules";
import styles from "./Sidebar.module.css";

export function Sidebar({ hermes = false }: { hermes?: boolean }) {
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const editorEnabled = useEditorEnabled();

  return (
    <nav className={styles.sidebar} aria-label="Primary">
      {/* Brand. The plan's sidebar spec is explicit — a hairline divider, "brand, then Library · Discover …" — and
          the markup started straight at the nav items, so the desktop chrome opened on a floating row of icons with
          nothing anchoring the column. It is a link home, which is also the one affordance a desktop nav is
          expected to have and did not: there was no way back to the library from the sidebar itself. */}
      <Link to="/" className={styles.brand}>
        <span className={styles.brandMark} aria-hidden="true">
          🐴
        </span>
        <span className={styles.brandName}>Mochil</span>
      </Link>
      <div className={styles.divider} role="presentation" />
      {navPlaces({ hermes, editor: editorEnabled }).map((place) => {
        const Icon = place.icon;
        const active = pathname.startsWith(place.to);
        return (
          <Link key={place.id} to={place.to} className={active ? `${styles.place} ${styles.active}` : styles.place}>
            <Icon size={20} />
            <span>{place.label}</span>
          </Link>
        );
      })}
    </nav>
  );
}