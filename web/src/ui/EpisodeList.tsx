// EpisodeList — the show page's episode rows (24 Dec 2026 redesign): a wide 16:9 thumbnail, episode number and
// title, a short description, time left or Watched, and the watched toggle. The row button opens the episode;
// the watched toggle is a sibling so a tap on it never navigates. The loading state reuses the same row geometry
// so the list does not jump when episodes arrive. Tokens only (L3); container queries, not @media (L7).
import { CoverImage } from "./CoverImage";
import { IconButton } from "./IconButton";
import { Skeleton } from "./Skeleton";
import type { ReactNode } from "react";
import styles from "./EpisodeList.module.css";

export interface EpisodeListItem {
  id: string;
  number?: number | undefined;
  title: string;
  description?: string | undefined;
  coverUrl: string;
  /** 0–1, shown as the slim bar on the thumbnail when in progress. */
  progress?: number | undefined;
  finished?: boolean | undefined;
  /** "24 min left", "42 min left" or "Watched" — plain text beside the row, never inside a control. */
  timeLabel?: string | undefined;
  /** Trailing control (the feature's watched toggle, which owns its mutation); the primitive's own toggle is
      used when this is omitted. */
  action?: ReactNode;
  watched?: boolean | undefined;
  /** Full accessible name for the built-in watched toggle, e.g. "Mark Pilot as watched". */
  watchedLabel?: string | undefined;
  onToggleWatched?: (() => void) | undefined;
  onOpen: () => void;
}

export interface EpisodeListProps {
  episodes: EpisodeListItem[];
  loading?: boolean | undefined;
  loadingCount?: number | undefined;
}

export function EpisodeList({ episodes, loading = false, loadingCount = 4 }: EpisodeListProps) {
  if (loading) {
    return (
      <div className={styles.wrap} data-episode-list-loading>
        <div className={styles.list}>
          {Array.from({ length: loadingCount }, (_, index) => (
            <div key={index} className={styles.rowWrap} aria-hidden="true">
              <div className={styles.open}>
                <span className={styles.thumb}>
                  <span className={styles.thumbFrame}>
                    <Skeleton width="100%" height="100%" />
                  </span>
                </span>
                <span className={styles.text}>
                  <span className={styles.titleSkeleton}>
                    <Skeleton width="58%" height="100%" />
                  </span>
                  <span className={styles.descSkeleton}>
                    <Skeleton width="100%" height="var(--font-size-13)" />
                    <Skeleton width="76%" height="var(--font-size-13)" />
                  </span>
                </span>
                <span className={styles.timeSkeleton}>
                  <Skeleton width="100%" height="100%" />
                </span>
              </div>
              <span className={styles.action}>
                <span className={styles.actionSkeleton}>
                  <Skeleton width="100%" height="100%" />
                </span>
              </span>
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className={styles.wrap}>
      <div className={styles.list} role="list">
        {episodes.map((episode) => (
          <div key={episode.id} className={styles.rowWrap} role="listitem">
            <button type="button" className={styles.open} onClick={episode.onOpen}>
              <span className={styles.thumb}>
                <CoverImage
                  src={episode.coverUrl}
                  alt=""
                  ratio="16x9"
                  radius="8"
                  fallbackTitle={episode.title}
                  progress={
                    episode.progress !== undefined && !episode.finished && episode.progress > 0.001
                      ? episode.progress
                      : undefined
                  }
                  finished={episode.finished}
                />
              </span>
              <span className={styles.text}>
                <span className={styles.heading}>
                  {episode.number !== undefined && <span className={styles.number}>{episode.number}.</span>}
                  <span className={styles.title}>{episode.title}</span>
                </span>
                {episode.description !== undefined && episode.description !== "" && (
                  <span className={styles.description}>{episode.description}</span>
                )}
              </span>
              {episode.timeLabel !== undefined && <span className={styles.time}>{episode.timeLabel}</span>}
            </button>
            <span className={styles.action}>
              {episode.action !== undefined ? (
                episode.action
              ) : (
                <IconButton
                  icon={episode.watched === true ? "watched" : "unwatched"}
                  filled={episode.watched === true}
                  label={episode.watchedLabel ?? `Mark ${episode.title}`}
                  active={episode.watched === true}
                  pressed={episode.watched === true}
                  onClick={episode.onToggleWatched}
                />
              )}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
