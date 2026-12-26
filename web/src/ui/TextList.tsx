// TextList — the shared borderless row list for a track queue or a chapter list: one leading fact (a clock or a
// number), a title and an optional second line. The active row carries the accent bar, every row has a 44px touch
// area and a focus ring, and the hairline lives here so the audio page owns no layout or inline border.
import styles from "./TextList.module.css";

export interface TextListItem {
  id: string;
  /** A short leading fact — the chapter start time or the queue position. */
  leading?: string | undefined;
  title: string;
  subtitle?: string | undefined;
  /** The row this list is currently playing or pointing at. */
  active?: boolean | undefined;
  onClick?: (() => void) | undefined;
}

export interface TextListProps {
  items: TextListItem[];
  label?: string | undefined;
}

export function TextList({ items, label }: TextListProps) {
  return (
    <ul className={styles.list} aria-label={label}>
      {items.map((item) => (
        <li key={item.id} className={styles.entry}>
          <button
            type="button"
            className={item.active === true ? `${styles.row} ${styles.active}` : styles.row}
            aria-current={item.active === true ? "true" : undefined}
            onClick={item.onClick}
          >
            {item.leading !== undefined && <span className={styles.leading}>{item.leading}</span>}
            <span className={styles.text}>
              <span className={styles.title}>{item.title}</span>
              {item.subtitle !== undefined && item.subtitle !== "" && (
                <span className={styles.subtitle}>{item.subtitle}</span>
              )}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
