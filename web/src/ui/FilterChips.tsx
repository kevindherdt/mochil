// FilterChips — the underlined text tabs that filter a shelf (books by reading state, podcasts by listening
// state, video by watched state). One component for every shelf kind; which tabs exist is a feature concern, not
// this primitive's. A proper tablist with roving tabindex and arrow/Home/End keys, so replacing the old segmented
// control on video shelves keeps its keyboard behaviour.
import { useRef, type KeyboardEvent } from "react";
import { Skeleton } from "./Skeleton";
import styles from "./FilterChips.module.css";

export interface FilterChipItem {
  id: string;
  label: string;
  /** Size of this filter's result set, drawn faint beside the label. Omitted (not zero) when the size isn't known
      yet, so a tab never lies with a placeholder 0. */
  count?: number | undefined;
}

export interface FilterChipsProps {
  items: FilterChipItem[];
  activeId?: string | undefined;
  /** Accessible name of the tablist. */
  label?: string | undefined;
  onSelect?: (id: string) => void;
}

export function FilterChips({ items, activeId, label, onSelect }: FilterChipsProps) {
  const buttons = useRef<Array<HTMLButtonElement | null>>([]);
  const activeIndex = items.findIndex((item) => item.id === activeId);
  // One tab stop: the selected tab is in the Tab order, the rest are reached with arrow keys.
  const tabbableIndex = activeIndex === -1 ? 0 : activeIndex;

  function choose(index: number): void {
    const item = items[index];
    if (item === undefined) return;
    onSelect?.(item.id);
    buttons.current[index]?.focus();
  }

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>, index: number): void {
    if (items.length === 0) return;
    switch (event.key) {
      case "ArrowRight":
      case "ArrowDown":
        event.preventDefault();
        choose((index + 1) % items.length);
        break;
      case "ArrowLeft":
      case "ArrowUp":
        event.preventDefault();
        choose((index - 1 + items.length) % items.length);
        break;
      case "Home":
        event.preventDefault();
        choose(0);
        break;
      case "End":
        event.preventDefault();
        choose(items.length - 1);
        break;
      default:
        break;
    }
  }

  return (
    <div className={styles.row} role="tablist" aria-label={label}>
      {items.map((item, index) => {
        const active = item.id === activeId;
        return (
          <button
            key={item.id}
            ref={(node) => {
              buttons.current[index] = node;
            }}
            type="button"
            role="tab"
            aria-selected={active}
            tabIndex={index === tabbableIndex ? 0 : -1}
            className={active ? `${styles.chip} ${styles.active}` : styles.chip}
            onClick={() => onSelect?.(item.id)}
            onKeyDown={(event) => handleKeyDown(event, index)}
          >
            {item.label}
            {item.count !== undefined && (
              <span className={styles.count} aria-hidden="true">
                {item.count.toLocaleString()}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

/** The loading shape of FilterChips: the same 44px tab row and hairline, with short label-sized placeholders, so
    a page that renders tabs once data settles does not jump when the tabs arrive. */
export function FilterChipsSkeleton({ count = 3 }: { count?: number | undefined }) {
  return (
    <div className={styles.row} aria-hidden="true" data-filter-chips-loading>
      {Array.from({ length: count }, (_, index) => (
        <span key={index} className={styles.chipSkeleton}>
          <Skeleton width={index === 0 ? "72px" : "64px"} height="var(--font-size-14)" />
        </span>
      ))}
    </div>
  );
}
