// GroupCard — one entry in the Series or Authors browse list.
//
// A series is drawn as a stack: the front cover plus two offset sheets behind it, because a single book cover with
// "Ancient Egypt · 7 books" underneath reads as a duplicate book card (that is what Kevin saw). The count is then
// confirmation, not the only clue. Authors are a single cover — one person is not a pile.
import type { ComponentType } from "react";
import { CoverImage } from "./CoverImage";
import styles from "./GroupCard.module.css";

export interface GroupCardProps {
  name: string;
  count: number;
  coverUrl?: string | undefined;
  /** Glyph on the artwork — UserRound for an author. Series get the stack instead, so they pass nothing. */
  kindIcon?: ComponentType<{ size?: number }> | undefined;
  /** True when the group holds several books (a series), which draws the stacked covers. */
  stack?: boolean;
  onClick?: () => void;
}

export function GroupCard({ name, count, coverUrl, kindIcon, stack = false, onClick }: GroupCardProps) {
  return (
    <button type="button" className={styles.card} onClick={onClick}>
      {stack ? (
        <div className={styles.stack}>
          <span className={`${styles.sheet} ${styles.sheetBack}`} aria-hidden="true" />
          <span className={`${styles.sheet} ${styles.sheetMiddle}`} aria-hidden="true" />
          <div className={styles.front}>
            <CoverImage src={coverUrl ?? ""} alt="" ratio="2x3" radius="8" />
          </div>
        </div>
      ) : (
        <CoverImage src={coverUrl ?? ""} alt="" ratio="2x3" radius="8" kindIcon={kindIcon} />
      )}
      <div className={styles.textBlock}>
        <p className={styles.name}>{name}</p>
        <p className={styles.count}>{count === 1 ? "1 book" : `${count} books`}</p>
      </div>
    </button>
  );
}
