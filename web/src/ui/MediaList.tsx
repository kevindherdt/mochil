// MediaList — the list counterpart of MediaGrid. Items are plain data (title/subtitle/cover/progress) rather than
// a card component, because a list row is not a card: if it grew its own per-family variants the two layouts would
// drift. Screens pass the same fields they pass to a card.
//
// `tiles` lays the same rows out in columns, each on its own surface — the resume rows on Discover ("Continue
// listening"), where one half-heard episode used to be a lone poster beside a page of empty space.
import type { ReactNode } from "react";
import { Icon, type IconName } from "./icons";
import { NowPlayingBadge, type NowPlayingCardState } from "./NowPlayingBadge";
import styles from "./MediaList.module.css";

export interface MediaListItem {
  id: string;
  title: string;
  subtitle?: string | undefined;
  coverUrl: string;
  /** Square artwork (a podcast, an album) instead of a 2:3 cover; the row height stays the same. */
  square?: boolean | undefined;
  /** 0–1. Drawn as the thin accent bar under the subtitle — never as a percentage label. */
  progress?: number | undefined;
  /** One short trailing line under the bar, e.g. "23 min left". */
  detail?: string | undefined;
  finished?: boolean | undefined;
  /** A meaning glyph instead of a cover thumbnail (untyped Jellyfin filename rows). */
  leadingIcon?: IconName | undefined;
  /** Present only while this item is the player's current track; draws the interactive badge on the artwork. */
  nowPlaying?: NowPlayingCardState | undefined;
  /** Optional trailing control rendered beside the row button (e.g. a quick watched toggle). */
  action?: ReactNode | undefined;
  onClick?: () => void;
}

export interface MediaListProps {
  items: MediaListItem[];
  /** Columns of rows, each on its own surface, instead of one plain stack. */
  tiles?: boolean;
  /** Unused visually for now, kept so a caller can pass the shelf's kind glyph when a row grows one. */
  kindIcon?: IconName | undefined;
}

export function MediaList({ items, tiles = false }: MediaListProps) {
  const list = (
    <div className={tiles ? `${styles.list} ${styles.tiles}` : styles.list} role="list">
      {items.map((item) => {
        const leadingIcon = item.leadingIcon;
        return (
        <div key={item.id} role="listitem" style={{ display: "contents" }}>
        {/* The row stays a real <button> (a sibling overlay holds the now-playing <button>, since one <button>
            cannot contain another) so its inherited UA button metrics do not change. */}
        <div className={styles.rowWrap}>
        <button type="button" className={styles.row} onClick={item.onClick}>
          {leadingIcon !== undefined ? (
            <span className={styles.leadingIcon} aria-hidden="true">
              <Icon name={leadingIcon} size="control" />
            </span>
          ) : (
            <span className={item.square ? `${styles.thumb} ${styles.thumbSquare}` : styles.thumb}>
              <img className={styles.thumbImage} src={item.coverUrl} alt="" loading="lazy" />
            </span>
          )}
          <span className={styles.text}>
            <p className={styles.title}>{item.title}</p>
            {item.subtitle && <p className={styles.subtitle}>{item.subtitle}</p>}
            {item.progress !== undefined && !item.finished && (
              <span className={styles.bar} data-progress>
                <span className={styles.barFill} style={{ width: `${Math.round(item.progress * 100)}%` }} />
              </span>
            )}
            {item.detail && <p className={styles.detail}>{item.detail}</p>}
          </span>
          {item.finished && (
            <span className={styles.done} aria-label="Finished">
              <Icon name="check" size="inline" />
            </span>
          )}
        </button>
        {item.action !== undefined && item.action !== null && (
          <span className={styles.action}>{item.action}</span>
        )}
        {item.nowPlaying && (
          <span className={item.square ? `${styles.thumbSlot} ${styles.thumbSlotSquare}` : styles.thumbSlot}>
            <NowPlayingBadge
              title={item.title}
              isPlaying={item.nowPlaying.isPlaying}
              onTogglePlay={item.nowPlaying.onTogglePlay}
            />
          </span>
        )}
        </div>
        </div>
        );
      })}
    </div>
  );
  // A wrapper, not the list itself: a container query cannot style the element it measures.
  return tiles ? <div className={styles.tilesContainer}>{list}</div> : list;
}
