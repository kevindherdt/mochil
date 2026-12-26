// Tag — one small token-coloured word, used for a diff item or a status mark. Not a pill row or a card fill:
// a quiet inline label whose colour comes from a tone or the theme's own tokens.
import type { ReactNode } from "react";
import styles from "./Tag.module.css";

export type TagTone = "neutral" | "accent" | "good" | "fair" | "poor" | "quiet";

export interface TagProps {
  children: ReactNode;
  tone?: TagTone;
  /** Monospace for identifiers (isbn:…, hardcover:…). */
  mono?: boolean;
  title?: string;
}

export function Tag({ children, tone = "neutral", mono = false, title }: TagProps) {
  const classes = [styles.tag, styles[tone], mono ? styles.mono : ""].filter(Boolean).join(" ");
  return (
    <span className={classes} title={title}>
      {children}
    </span>
  );
}
