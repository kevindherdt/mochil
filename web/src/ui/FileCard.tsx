// FileCard — the filename-card variant for an inferred/untyped Jellyfin view (a folder of loose release files).
// Text-first: a glyph and the filename, with no 2:3 artwork box reserving space for a poster that does not exist.
// It is a real link to the item detail, unlike the poster cards' button-style surfaces.
import { Link } from "@tanstack/react-router";
import { Icon, type IconName } from "./icons";
import styles from "./FileCard.module.css";

export interface FileCardProps {
  /** The release/file name — the card's primary text. */
  title: string;
  /** Optional second line (year, episode count). */
  subtitle?: string | undefined;
  /** A meaning glyph — the shelf's kind. */
  icon: IconName;
  /** Route path of the item detail. */
  to: string;
}

export function FileCard({ title, subtitle, icon, to }: FileCardProps) {
  return (
    <Link to={to} className={styles.card}>
      <span className={styles.icon} aria-hidden="true">
        <Icon name={icon} size="control" />
      </span>
      <span className={styles.text}>
        <span className={styles.title}>{title}</span>
        {subtitle !== undefined && subtitle !== "" && <span className={styles.subtitle}>{subtitle}</span>}
      </span>
    </Link>
  );
}
