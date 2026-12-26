// ThemePreview — one appearance tile: the theme's page, navigation, artwork and accent drawn from its own token
// colours, wrapped in a real pressed button (44px touch area, visible focus ring, aria-pressed). The colours reach
// CSS as custom properties so no surface, fill or border is painted by the screen itself.
import type { CSSProperties } from "react";
import { themeLabels, type CanonicalTheme, type ThemeMode } from "../lib/tokenMeta";
import { previewColors } from "./previewColors";
import { Icon } from "./icons";
import styles from "./ThemePreview.module.css";

export interface ThemePreviewProps {
  id: CanonicalTheme;
  selected: boolean;
  mode: ThemeMode;
  onSelect: (id: CanonicalTheme) => void;
}

export function ThemePreview({ id, selected, mode, onSelect }: ThemePreviewProps) {
  const colors = previewColors(id, mode);
  const vars = {
    "--preview-page": colors.page,
    "--preview-nav": colors.nav,
    "--preview-artwork": colors.artwork,
    "--preview-accent": colors.accent,
  } as CSSProperties;
  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={() => onSelect(id)}
      className={styles.tile}
      style={vars}
    >
      <span aria-hidden="true" className={styles.preview}>
        <span className={styles.nav}>
          <span className={`${styles.line} ${styles.lineAccent}`} />
          <span className={`${styles.line} ${styles.lineArtworkWide}`} />
          <span className={`${styles.line} ${styles.lineArtworkNarrow}`} />
        </span>
        <span className={styles.main}>
          <span className={styles.artwork} />
          <span className={`${styles.line} ${styles.lineBarAccent}`} />
        </span>
      </span>
      <span className={styles.label}>
        <span className={styles.name}>{themeLabels[id]}</span>
        {selected && (
          <span className={styles.check} aria-hidden="true">
            <Icon name="check" size="inline" />
          </span>
        )}
      </span>
    </button>
  );
}
