// CoverImage — the artwork box every card family shares: 2:3 (books/video), 1:1 (music) or 16:9 (wide), with
// quiet overlay slots: a top-right bookmark / Vol. N / audio stack, a top-left kind glyph, a bottom-left finished
// check and format label, and the now-playing control bottom-right. Progress is a slim bar flush with the bottom
// edge (Kevin, 24 Dec 2026 redesign: artwork is the interface; overlays stay quiet). An item with no artwork (or
// whose artwork fails to load) gets a designed fallback — a themed panel carrying its title.
//
// `whole` shows the complete cover centered in the frame over a backdrop made from the same image, instead of
// cropping it to fill. Audio covers are square (podcasts/music) or portrait (audiobooks), so cropping them into a
// wide or portrait frame cuts off the name printed on them (Kevin, 24 Dec 2026).
import { useState, type ReactNode } from "react";
import { Icon, type IconName } from "./icons";
import styles from "./CoverImage.module.css";
import { Skeleton } from "./Skeleton";

export interface CoverImageProps {
  src: string;
  alt: string;
  ratio?: "2x3" | "1x1" | "16x9";
  topRight?: ReactNode | undefined;
  /** Bottom-right slot on the artwork, opposite the finished badge — the now-playing control lives here so it
      never covers the cover's printed title. */
  bottomRight?: ReactNode | undefined;
  /** What kind of item this is (book / audiobook / manga / …), as a small glyph in the cover's top-left corner.
      Callers pass it only in mixed rows; a single-kind shelf omits it. */
  kindIcon?: IconName | undefined;
  /** 0–1. Renders a slim accent bar flush with the artwork's bottom edge — nothing else (no percentage label). */
  progress?: number | undefined;
  /** Renders a small green check badge instead of a progress bar — mutually exclusive with `progress`. */
  finished?: boolean | undefined;
  /** A one-line format/status string on a quiet bottom-left label, e.g. "4K HDR · Direct Play". */
  formatLabel?: string | undefined;
  /** Title shown in the designed fallback when there is no artwork (or it failed to load). */
  fallbackTitle?: string | undefined;
  /** Corner step for the artwork. Cards sit at 12; an inset standalone preview may use 8. */
  radius?: "8" | "12";
  /** Show the whole cover centered inside the frame (never cropped), over a backdrop made from the same image.
      Used for audio artwork (square podcasts/music, portrait audiobooks) in wide or portrait frames. */
  whole?: boolean | undefined;
}

export function CoverImage({
  src,
  alt,
  ratio = "2x3",
  topRight,
  bottomRight,
  kindIcon,
  progress,
  finished,
  formatLabel,
  fallbackTitle,
  radius = "12",
  whole = false,
}: CoverImageProps) {
  const radiusClass = radius === "8" ? styles.radius8 : styles.radius12;
  // Images arrive over the network and can render top-to-bottom for a moment on a slow connection or a large
  // cover (Kevin, 22 Nov 2026: "I can literally sometimes see the cover loading like it's a static page line by
  // line"). A shimmering placeholder covers that instead of exposing the raw partial decode.
  //
  // Three states, not two: `failed` has to be its own. A failed load settles on the fallback panel: no pulsing
  // forever, and the title is still legible. A changed src is a different picture, so the status is tracked
  // against the src it belongs to instead of being reset by an effect.
  const [state, setState] = useState<{ src: string; status: "loading" | "loaded" | "failed" }>({
    src,
    status: src ? "loading" : "failed",
  });
  const status = state.src === src ? state.status : src ? "loading" : "failed";
  const settle = (next: "loaded" | "failed") => setState({ src, status: next });
  const loaded = status === "loaded";
  const ratioClass = ratio === "2x3" ? styles.ratio2x3 : ratio === "1x1" ? styles.ratio1x1 : styles.ratio16x9;
  const percent = progress === undefined ? 0 : Math.round(progress * 100);

  return (
    <div
      className={`${styles.cover} ${radiusClass} ${ratioClass}${whole ? ` ${styles.whole}` : ""}`}
      data-artwork-ratio={ratio}
      data-artwork-whole={whole ? "" : undefined}
    >
      {status === "loading" && (
        <div className={styles.skeletonLayer}>
          <Skeleton width="100%" height="100%" />
        </div>
      )}
      {whole && src !== "" && status === "loaded" && (
        <div className={styles.backdrop} aria-hidden="true">
          <img className={styles.backdropImage} data-artwork-backdrop src={src} alt="" loading="lazy" />
        </div>
      )}
      {/* An empty src is not "no request" — the browser resolves it to the page's own URL, which happily fires
          onLoad and marks a blank tray as a loaded cover. So nothing is rendered at all when there is no URL. */}
      {src !== "" && (
        <img
          className={`${styles.image}${whole ? ` ${styles.imageWhole}` : ""} ${loaded ? styles.imageLoaded : styles.imageLoading}`}
          data-artwork-image
          src={src}
          alt={alt}
          loading="lazy"
          onLoad={() => settle("loaded")}
          onError={() => settle("failed")}
        />
      )}
      {status === "failed" && <div className={styles.fallback} data-artwork-fallback data-title={fallbackTitle ?? alt} />}
      {kindIcon !== undefined && (
        <span className={styles.kindIcon} aria-hidden="true" data-kind-glyph>
          <Icon name={kindIcon} size="inline" />
        </span>
      )}
      {topRight && <div className={styles.topRight}>{topRight}</div>}
      {(finished || formatLabel) && (
        <div className={styles.bottomLeft}>
          {finished && (
            <div className={styles.finishedBadge} aria-label="Finished">
              <Icon name="check" size="inline" />
            </div>
          )}
          {formatLabel && <div className={styles.formatLabel}>{formatLabel}</div>}
        </div>
      )}
      {bottomRight && <div className={styles.bottomRight}>{bottomRight}</div>}
      {progress !== undefined && (
        <div
          className={styles.progressTrack}
          data-progress
          role="progressbar"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={percent}
        >
          <div className={styles.progressFill} style={{ width: `${percent}%` }} />
        </div>
      )}
    </div>
  );
}
