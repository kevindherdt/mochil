// PillRow — the library/media-type switcher (ui-overhaul-plan.md §4 "Header, phone"). Purely presentational and
// data-driven: real library ids/names/icons are a feature concern (whoever wires the real Library screen), not
// this primitive's — it only knows how to render a selectable, scrollable row of icon+label pills.
import type { ComponentType, ReactNode } from "react";
import styles from "./PillRow.module.css";

export interface PillRowItem {
  id: string;
  label: string;
  icon?: ComponentType<{ size?: number }>;
}

export interface PillRowProps {
  items: PillRowItem[];
  activeId?: string | undefined;
  onSelect?: (id: string) => void;
  /** e.g. an overflow `⋯` button for destinations that don't fit the row (plan §6: Series/Authors/All move
      behind it). */
  trailing?: ReactNode;
}

export function PillRow({ items, activeId, onSelect, trailing }: PillRowProps) {
  return (
    <div className={styles.row} role="tablist">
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
            {Icon && <Icon size={15} />}
            <span>{item.label}</span>
          </button>
        );
      })}
      {trailing}
    </div>
  );
}
