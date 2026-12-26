// MediaCard — the boxless shell every media card family (book, video, music, group, wide) shares. Kevin,
// 24 Dec 2026: artwork is the interface, boxes and pills are not. The card carries no border, fill, padding or
// box shadow; the artwork sits in `.art` (radius 12, soft shadow) and hover scales only that artwork. Below it
// the title is one line of 15/600 in the UI face, followed by a 13px muted second line.
import type { ReactNode } from "react";
import { usePointerFine } from "../shell/usePointerFine";
import styles from "./MediaCard.module.css";

export interface MediaCardProps {
  /** The artwork element (CoverImage, or GroupCard's cover stack). */
  artwork: ReactNode;
  title: string;
  /** The muted second line; may be a row (the wide Continue watching card's episode + time left). */
  subtitle?: ReactNode;
  /** Controls inside the artwork (bookmark, now-playing) need a div[role=button] root: a <button> cannot legally
   *  contain another interactive control. */
  interactiveDescendants?: boolean;
  /** Sibling overlay over a square artwork box, e.g. MusicCard's now-playing badge. */
  overlay?: ReactNode | undefined;
  onClick?: (() => void) | undefined;
}

export function MediaCard({ artwork, title, subtitle, interactiveDescendants = false, overlay, onClick }: MediaCardProps) {
  // Hover scale belongs to hover-capable devices only; on touch a tap leaves :hover stuck and an enlarged card.
  const hoverCapable = usePointerFine();
  const cardClass = hoverCapable ? `${styles.card} ${styles.hoverable}` : styles.card;
  const content = (
    <>
      <div className={styles.art}>{artwork}</div>
      <div className={styles.textBlock}>
        <p className={styles.title}>{title}</p>
        {subtitle !== undefined && subtitle !== null && <div className={styles.subtitle}>{subtitle}</div>}
      </div>
    </>
  );

  return (
    <div className={styles.wrap}>
      {interactiveDescendants ? (
        <div
          role="button"
          tabIndex={0}
          className={cardClass}
          onClick={onClick}
          onKeyDown={(event) => {
            // Only the card itself answers Enter/Space — a key pressed inside a bookmark must not also open it.
            if (event.target !== event.currentTarget) return;
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              onClick?.();
            }
          }}
        >
          {content}
        </div>
      ) : (
        <button type="button" className={cardClass} onClick={onClick}>
          {content}
        </button>
      )}
      {overlay !== undefined && overlay !== null && <span className={styles.overlay}>{overlay}</span>}
    </div>
  );
}
