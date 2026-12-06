import styles from "./CatMark.module.css";

/** The Mochi brand mark: a fluffy cat head, as a CSS mask rather than an `<img>`.
 *
 *  The shape lives in one file, `web/public/cat-mark.svg`, which is also what the icon renderer
 *  (`web/scripts/render-icons.mjs`) turns into the favicon, the PWA icon set and the Android adaptive-icon layers.
 *  Masking instead of `<img>` is what lets the mark take `currentColor`: an `<img>` would paint the SVG's own fill, so
 *  the logo could not follow a palette swap and would be the one element on screen that stays the same colour in all
 *  seven themes. */
export function CatMark({ size = 20 }: { size?: number }) {
  return (
    <span
      className={styles.mark}
      style={{ width: size, height: size }}
      // Decorative: it sits inside a link that already announces "Mochil" (and the caller marks the wrapper
      // aria-hidden), so a label here would be read twice.
      aria-hidden="true"
    />
  );
}
