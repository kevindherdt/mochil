// DetailHeader — the shared detail-page header (24 Dec 2026 redesign): artwork is the interface. A full-width
// backdrop (the item's real backdrop, else a strongly blurred copy of its poster, else a theme gradient) fades
// into the page; the poster, display title (44 desktop / 36 phone), one facts line, a clamped description with a
// More control, the action row and any option menus sit over it.
//
// Text over artwork is always #fff on a scrim of at least 82% of --elev-rgb, which is the same threshold
// CoverImage documents for holding >= 4.5:1 over a worst-case white cover in the light theme. E-ink drops the
// artwork, scrim and gradient entirely and uses the flat theme surface and theme ink. Tokens only (L3).
import { useId, useState, type ReactNode } from "react";
import { CoverImage } from "./CoverImage";
import { IconButton } from "./IconButton";
import { Skeleton } from "./Skeleton";
import styles from "./DetailHeader.module.css";

/** Descriptions longer than this get the More/Less disclosure; shorter ones stay fully visible. */
const LONG_DESCRIPTION = 160;

export interface DetailHeaderProps {
  title: string;
  /** One line of facts under the title, joined with "·". */
  facts?: ReactNode[] | undefined;
  description?: string | undefined;
  /** Real landscape backdrop when the API sends one. */
  backdropUrl?: string | undefined;
  /** Hide the framed poster while keeping the backdrop/title/facts/actions (Discover's hero). */
  showPoster?: boolean | undefined;
  /** Poster (or square audio artwork); also the fallback backdrop. */
  posterUrl?: string | undefined;
  posterAlt?: string | undefined;
  posterRatio?: "2x3" | "1x1" | undefined;
  onBack?: (() => void) | undefined;
  /** One row of icon actions; the first/primary control is an IconButton with variant="primary" large. */
  actions?: ReactNode;
  /** Label Value option menus (Version / Audio / Subtitles) on one wrapping line. */
  options?: ReactNode;
}

export function DetailHeader({
  title,
  facts,
  description,
  backdropUrl,
  showPoster = true,
  posterUrl,
  posterAlt,
  posterRatio = "2x3",
  onBack,
  actions,
  options,
}: DetailHeaderProps) {
  const [expanded, setExpanded] = useState(false);
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  const descId = useId();

  const hasBackdrop = backdropUrl !== undefined && backdropUrl !== "" && failedUrl !== backdropUrl;
  const hasPoster = posterUrl !== undefined && posterUrl !== "";
  const backdropKind: "image" | "poster" | "gradient" = hasBackdrop
    ? "image"
    : hasPoster && failedUrl !== posterUrl
      ? "poster"
      : "gradient";
  const isLong = description !== undefined && description.length > LONG_DESCRIPTION;
  const showDescription = description !== undefined && description !== "";
  const hasFacts = facts !== undefined && facts.length > 0;

  return (
    <div className={styles.wrap} data-detail-header>
      <section className={styles.hero}>
        <div className={styles.backdrop} aria-hidden="true" data-detail-backdrop={backdropKind}>
          {backdropKind === "image" && (
            <img
              className={styles.backdropImage}
              data-detail-backdrop-image
              src={backdropUrl}
              alt=""
              loading="lazy"
              onError={() => setFailedUrl(backdropUrl ?? null)}
            />
          )}
          {backdropKind === "poster" && (
            <img
              className={`${styles.backdropImage} ${styles.backdropPoster}`}
              data-detail-backdrop-poster
              src={posterUrl}
              alt=""
              loading="lazy"
              onError={() => setFailedUrl(posterUrl ?? null)}
            />
          )}
          {backdropKind === "gradient" && <div className={styles.backdropGradient} data-detail-backdrop-gradient />}
          <div className={styles.scrim} data-detail-scrim />
        </div>

        {onBack !== undefined && (
          <div className={styles.back}>
            <IconButton icon="back" label="Back" onClick={onBack} />
          </div>
        )}

        <div className={styles.det}>
          {showPoster && (
            <div className={styles.poster} data-detail-poster>
              <CoverImage
                src={posterUrl ?? ""}
                alt={posterAlt ?? title}
                ratio={posterRatio}
                fallbackTitle={title}
                radius="12"
              />
            </div>
          )}
          <div className={styles.info}>
            <h1 className={styles.title}>{title}</h1>
            {hasFacts && facts !== undefined && (
              <p className={styles.facts}>
                {facts.map((fact, index) => (
                  <span key={index} className={styles.fact}>
                    {index > 0 && (
                      <span className={styles.sep} aria-hidden="true">
                        {" · "}
                      </span>
                    )}
                    {fact}
                  </span>
                ))}
              </p>
            )}
            {showDescription && (
              <div className={styles.descWrap}>
                <p
                  id={descId}
                  className={isLong && !expanded ? `${styles.desc} ${styles.clamped}` : styles.desc}
                  data-detail-description
                >
                  {description}
                </p>
                {isLong && (
                  <button
                    type="button"
                    className={styles.more}
                    aria-expanded={expanded}
                    aria-controls={descId}
                    onClick={() => setExpanded((value) => !value)}
                  >
                    {expanded ? "Less" : "More"}
                  </button>
                )}
              </div>
            )}
            {actions !== undefined && actions !== null && <div className={styles.actions}>{actions}</div>}
            {options !== undefined && options !== null && <div className={styles.options}>{options}</div>}
          </div>
        </div>
      </section>
    </div>
  );
}

/** Detail page body below the full-bleed header: one padded column shared by every detail screen.
 *  `wide` drops the reading-width cap for rows that are full-width rails (Discover). */
export function DetailBody({ children, wide = false }: { children: ReactNode; wide?: boolean | undefined }) {
  return <div className={wide ? `${styles.body} ${styles.bodyWide}` : styles.body}>{children}</div>;
}

/** The loading shape of DetailHeader — same hero, poster, title, facts, description and action geometry. */
export function DetailHeaderSkeleton({
  posterRatio = "2x3",
  options = false,
}: {
  posterRatio?: "2x3" | "1x1" | undefined;
  options?: boolean | undefined;
}) {
  return (
    <div className={styles.wrap} data-detail-skeleton>
      <section className={styles.hero} aria-hidden="true">
        <div className={styles.backdrop}>
          <div className={styles.backdropGradient} />
          <div className={styles.scrim} />
        </div>
        <div className={styles.back}>
          <span className={styles.backSkeleton}>
            <Skeleton width="100%" height="100%" />
          </span>
        </div>
        <div className={styles.det}>
          <div className={styles.poster}>
            <div className={posterRatio === "1x1" ? styles.posterSquare : styles.posterPortrait}>
              <Skeleton width="100%" height="100%" />
            </div>
          </div>
          <div className={styles.info}>
            <div className={styles.titleSkeleton}>
              <Skeleton width="72%" height="100%" />
            </div>
            <div className={styles.factsSkeleton}>
              <Skeleton width="56%" height="100%" />
            </div>
            <div className={styles.descSkeleton}>
              <Skeleton width="100%" height="var(--font-size-16)" />
              <Skeleton width="88%" height="var(--font-size-16)" />
              <div className={styles.moreSkeleton} data-detail-more-skeleton>
                <Skeleton width="44px" height="var(--font-size-13)" />
              </div>
            </div>
            <div className={styles.actions}>
              <span className={styles.primarySkeleton}>
                <Skeleton width="100%" height="100%" />
              </span>
              <span className={styles.actionSkeleton}>
                <Skeleton width="100%" height="100%" />
              </span>
              <span className={styles.actionSkeleton}>
                <Skeleton width="100%" height="100%" />
              </span>
              <span className={styles.actionSkeleton}>
                <Skeleton width="100%" height="100%" />
              </span>
            </div>
            {options && (
              <div className={styles.options}>
                <span className={styles.optionSkeleton}>
                  <Skeleton width="100%" height="100%" />
                </span>
                <span className={styles.optionSkeleton}>
                  <Skeleton width="100%" height="100%" />
                </span>
                <span className={styles.optionSkeleton}>
                  <Skeleton width="100%" height="100%" />
                </span>
              </div>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}
