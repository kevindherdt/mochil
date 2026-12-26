// CatalogRow — one tappable catalog on a Jellyfin connection's hub screen: name, optional item count and a
// chevron, full-width and a single button so the whole row is one tab stop (D-pad/Enter/Space friendly).
//
// The row is data-driven like FilterChips and DestinationRow: it knows no route and no count formatting rules
// beyond the display of a known number, so the hub owns where a click goes. Tokens only (L3).
import { Icon } from "./icons";
import styles from "./CatalogRow.module.css";

export interface CatalogRowProps {
  label: string;
  /** Item total when known; omitted (not zero) turns off the count column so a row never lies with a placeholder. */
  count?: number | undefined;
  onClick: () => void;
}

export function CatalogRow({ label, count, onClick }: CatalogRowProps) {
  return (
    <button type="button" className={styles.row} onClick={onClick}>
      <span className={styles.name}>{label}</span>
      {count !== undefined && (
        <span className={styles.count} aria-hidden="true">
          {count.toLocaleString()}
        </span>
      )}
      <span className={styles.chevron} aria-hidden="true">
        <Icon name="disclosure" size="inline" />
      </span>
    </button>
  );
}
