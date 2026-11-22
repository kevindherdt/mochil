// BookCard — shared by books, audiobooks, light novels and Storyteller (shelf-card parity). Cover (2:3, radius
// 12) → title → author → one pill. Reading state per Kevin's ruling: a thin accent bar while in progress, a
// small green check badge when finished — no percentage text, no second overlay line.
import { Bookmark, Headphones } from "lucide-react";
import { CoverImage } from "./CoverImage";
import { Pill } from "./Pill";
import styles from "./BookCard.module.css";

export interface BookCardProps {
  title: string;
  author: string;
  coverUrl: string;
  /** The one pill below the text block, e.g. "Light Novel", "Book & Audiobook", "To Read". */
  tag?: string | undefined;
  /** Series position, rendered as a small "Vol. N" plate (top-right, alongside the bookmark). */
  seriesIndex?: number | undefined;
  /** 0–1 reading progress. Omit (or pass `finished`) when there's nothing to show. */
  progress?: number | undefined;
  finished?: boolean | undefined;
  /** Audio edition exists (narrated/Whispersync) — shown as a small headphones badge, top-right. */
  hasAudio?: boolean;
  saved?: boolean;
  onToggleSave?: () => void;
  onClick?: () => void;
}

export function BookCard({
  title,
  author,
  coverUrl,
  tag,
  seriesIndex,
  progress,
  finished,
  hasAudio,
  saved,
  onToggleSave,
  onClick,
}: BookCardProps) {
  return (
    <button type="button" className={styles.card} onClick={onClick}>
      <CoverImage
        src={coverUrl}
        alt=""
        ratio="2x3"
        progress={finished ? undefined : progress}
        finished={finished}
        topRight={
          <>
            {seriesIndex !== undefined && <span style={{ fontSize: "var(--font-size-11)", color: "#fff" }}>Vol. {seriesIndex}</span>}
            {hasAudio && <Headphones size={13} color="#fff" />}
            {onToggleSave && (
              <button
                type="button"
                onClick={(event) => {
                  event.stopPropagation();
                  onToggleSave();
                }}
                aria-label={saved ? "Remove bookmark" : "Save"}
                aria-pressed={saved}
                style={{ background: "none", border: "none", padding: 0, cursor: "pointer", color: "#fff", display: "flex" }}
              >
                <Bookmark size={15} fill={saved ? "currentColor" : "none"} />
              </button>
            )}
          </>
        }
      />
      <div className={styles.textBlock}>
        <p className={styles.title}>{title}</p>
        <p className={styles.author}>{author}</p>
        {tag && <Pill>{tag}</Pill>}
      </div>
    </button>
  );
}
