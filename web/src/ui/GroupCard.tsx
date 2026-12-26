// GroupCard — one entry in a Series, Authors, Collections or audio-group browse list.
//
// A series is drawn as a stack: the front cover plus two offset sheets behind it, because a single book cover with
// "Ancient Egypt · 7 books" underneath reads as a duplicate book card (that is what Kevin saw). The count is then
// confirmation, not the only clue. Authors are a single cover — one person is not a pile.
//
// 24 Dec 2026: the card is boxless like the other media cards — artwork is the card, title below at 15/600 on one
// line, the count line at 13 muted.
import type { IconName } from "./icons";
import { CoverImage } from "./CoverImage";
import { MediaCard } from "./MediaCard";
import styles from "./GroupCard.module.css";

export interface GroupCardProps {
  name: string;
  count: number;
  coverUrl?: string | undefined;
  /** Meaning glyph on the artwork — "author" for an author in a mixed row. Series get the stack instead. */
  kindIcon?: IconName | undefined;
  /** True when the group holds several books (a series), which draws the stacked covers. */
  stack?: boolean;
  /** 2:3 for a book series/author; 1:1 for an album/artist (square artwork, same as MusicCard). */
  ratio?: "2x3" | "1x1";
  /** Overrides the default "N books" line — an album says "N tracks", an artist says "N albums" or "N tracks". */
  countLabel?: string;
  onClick?: () => void;
}

export function GroupCard({ name, count, coverUrl, kindIcon, stack = false, ratio = "2x3", countLabel, onClick }: GroupCardProps) {
  const label = countLabel ?? (count === 1 ? "1 book" : `${count} books`);
  return (
    <MediaCard
      onClick={onClick}
      title={name}
      subtitle={label}
      artwork={
        stack ? (
          <div className={styles.stack}>
            <span className={`${styles.sheet} ${styles.sheetBack}`} aria-hidden="true" />
            <span className={`${styles.sheet} ${styles.sheetMiddle}`} aria-hidden="true" />
            <div className={styles.front}>
              <CoverImage src={coverUrl ?? ""} alt="" ratio={ratio} radius="12" fallbackTitle={name} />
            </div>
          </div>
        ) : (
          <CoverImage src={coverUrl ?? ""} alt="" ratio={ratio} radius="12" fallbackTitle={name} kindIcon={kindIcon} />
        )
      }
    />
  );
}
