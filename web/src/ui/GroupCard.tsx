// GroupCard — one entry in the Series or Authors browse list (representative cover, name, book count). Same
// anatomy as BookCard so a grouped shelf still reads as the same library, just organised differently.
import type { ComponentType } from "react";
import { CoverImage } from "./CoverImage";
import styles from "./GroupCard.module.css";

export interface GroupCardProps {
  name: string;
  count: number;
  coverUrl?: string | undefined;
  /** Glyph for what is being grouped — Layers for a series, UserRound for an author. */
  kindIcon?: ComponentType<{ size?: number }> | undefined;
  onClick?: () => void;
}

export function GroupCard({ name, count, coverUrl, kindIcon, onClick }: GroupCardProps) {
  return (
    <button type="button" className={styles.card} onClick={onClick}>
      <CoverImage src={coverUrl ?? ""} alt="" ratio="2x3" kindIcon={kindIcon} />
      <div className={styles.textBlock}>
        <p className={styles.name}>{name}</p>
        <p className={styles.count}>{count === 1 ? "1 book" : `${count} books`}</p>
      </div>
    </button>
  );
}
