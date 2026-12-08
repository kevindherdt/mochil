// Rail — a horizontally scrolling shelf, laid out with the same column ladder as MediaGrid.
//
// It used to freeze every child at 128px (`flex: 0 0 128px`). That was the whole of Discover's awkwardness: the
// library showed ~226px cards at 1440px while Discover showed 120px ones, nine-to-a-row across a 1228px content
// column, with the ninth sliced off by the edge fade. Two sizes of the same card on two screens reads as two
// products, and the row had no rhythm: 9 × 128 + 8 × 12 = 1248 into 1228, so it always ended mid-card.
//
// The width is now derived from the container, using MediaGrid's breakpoints and gaps minus one gutter step. That
// keeps a rail card within about 10% of a grid card at every width (the actual complaint), while guaranteeing the row
// overflows by roughly one card however wide the screen is — which shows a sliver of the next card and tells a reader
// the shelf scrolls, without spending space on an arrow or a scrollbar.
//
// TWO elements, not one: `.frame` is the container query's subject and `.rail` is the scroller. An element cannot
// query its own size, so folding them together makes every `@container` rule in the stylesheet dead — the ladder
// silently stops at the phone step and the gutters stop matching the widths they are computed against. MediaGrid has
// the same split. `tests/ui/rail-ladder.test.ts` asserts it.
//
// Keep the ladder in step with MediaGrid.module.css. They are deliberately two rules, not one: a grid picks a column
// COUNT for a fixed row, a rail picks a card WIDTH for an open-ended row, so sharing the declaration would force one
// of the two to express its layout in the other's terms.
import type { ReactNode } from "react";
import styles from "./Rail.module.css";

export interface RailProps {
  children: ReactNode;
  /** Accessible name for the row, since a rail usually sits under a visible heading that isn't part of it. */
  label: string;
}

export function Rail({ children, label }: RailProps) {
  return (
    <div className={styles.frame}>
      <div className={styles.rail} role="list" aria-label={label}>
        {children}
      </div>
    </div>
  );
}
