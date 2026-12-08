// DestinationRow — one line per place: a glyph, a name, a sentence saying what is behind it, a chevron.
//
// A destination is a navigation, so the row is an anchor, not a button: wrapping a button in a link nests one control
// inside another and leaves the hit box on the inline wrapper instead of the row (the same trap LinkButton documents).
// It lives in ui/ because law L2 says a screen owns no layout, and this is nothing but layout: it knows no route, no
// caption and no icon of its own — it is handed all three, the way Menu and FilterChips are.
//
// The description is clamped to two lines. Twelve of these stack, so a row that can grow to three lines turns the list
// into a wall, and the height of the row is what makes the target easy to hit.
import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import type { ComponentType } from "react";
import styles from "./DestinationRow.module.css";

export interface DestinationRowProps {
  /** Route path this row opens. */
  to: string;
  /** The place's name — the row's heading and its anchor text. */
  title: string;
  /** One sentence on what is behind the row. Read by someone deciding whether to open it. */
  description: string;
  icon: ComponentType<{ size?: number }>;
}

export function DestinationRow({ to, title, description, icon: Icon }: DestinationRowProps) {
  return (
    <Link to={to} className={styles.row}>
      <span className={styles.glyph} aria-hidden="true">
        <Icon size={17} />
      </span>
      <span className={styles.text}>
        <span className={styles.name}>{title}</span>
        <span className={styles.description}>{description}</span>
      </span>
      <span className={styles.chevron} aria-hidden="true">
        <ChevronRight size={16} />
      </span>
    </Link>
  );
}
