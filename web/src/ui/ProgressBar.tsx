// ProgressBar — a thin token-coloured progress line for a background job. Shaped like the player's own line so
// both read as the same quiet bar, and it keeps the inline fill out of feature screens.
import styles from "./ProgressBar.module.css";

export interface ProgressBarProps {
  /** 0–1. */
  value: number;
  /** Accessible name; omit when the surrounding row already describes what is progressing. */
  label?: string | undefined;
}

export function ProgressBar({ value, label }: ProgressBarProps) {
  const clamped = Math.max(0, Math.min(1, value));
  const percent = Math.round(clamped * 100);
  return (
    <div
      className={styles.track}
      role="progressbar"
      aria-label={label}
      aria-valuenow={percent}
      aria-valuemin={0}
      aria-valuemax={100}
    >
      <div className={styles.fill} style={{ width: `${percent}%` }} />
    </div>
  );
}
