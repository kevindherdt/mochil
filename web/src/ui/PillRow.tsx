// PillRow — the library/media-type switcher (ui-overhaul-plan.md §4 "Header, phone"). Purely presentational and
// data-driven: real library ids/names/icons are a feature concern (whoever wires the real Library screen), not
// this primitive's — it only knows how to render a selectable, scrollable row of icon+label pills.
//
// The pills scroll; `trailing` is pinned outside that scroll box so a control placed there (the books/series/
// authors Select) stays reachable at any width instead of scrolling off the right edge with the pills.
import type { ComponentType, ReactNode } from "react";
import styles from "./PillRow.module.css";

export interface PillRowItem {
  id: string;
  label: string;
  /** Lucide-style glyph. `strokeWidth` is allowed because a 12px glyph needs a slightly heavier stroke to stay
      legible at the mock-up's pill size. */
  icon?: ComponentType<{ size?: number; strokeWidth?: number }>;
}

export interface PillRowProps {
  items: PillRowItem[];
  activeId?: string | undefined;
  onSelect?: (id: string) => void;
  /** A control pinned at the right edge, outside the scrolling pills (the browse-by Select, or an overflow `⋯`). */
  trailing?: ReactNode;
}

export function PillRow({ items, activeId, onSelect, trailing }: PillRowProps) {
  return (
    <div className={styles.row}>
      <div className={styles.scroll} role="tablist">
        {items.map((item) => {
          const Icon = item.icon;
          const active = item.id === activeId;
          return (
            <button
              key={item.id}
              type="button"
              role="tab"
              aria-selected={active}
              className={active ? `${styles.pill} ${styles.active}` : styles.pill}
              onClick={() => onSelect?.(item.id)}
            >
              {Icon && <Icon size={12} strokeWidth={2.2} />}
              <span>{item.label}</span>
            </button>
          );
        })}
      </div>
      {trailing}
    </div>
  );
}
