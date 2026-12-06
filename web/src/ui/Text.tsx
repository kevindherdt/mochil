// Text/Heading — the type scale, applied (plan §4.3).
import type { ElementType, ReactNode } from "react";
import type { FontSizeKey } from "../lib/tokenMeta";
import styles from "./Text.module.css";

export interface TextProps {
  children: ReactNode;
  size?: FontSizeKey;
  muted?: boolean;
  tone?: "default" | "error" | "warning";
  as?: ElementType;
}

export function Text({ children, size = "14", muted, tone = "default", as: Tag = "p" }: TextProps) {
  const classes = [styles.text];
  if (muted) classes.push(styles.muted);
  if (tone === "error") classes.push(styles.error);
  if (tone === "warning") classes.push(styles.warning);
  return (
    <Tag className={classes.join(" ")} style={{ fontSize: `var(--font-size-${size})` }}>
      {children}
    </Tag>
  );
}

export interface HeadingProps {
  children: ReactNode;
  size?: FontSizeKey;
  /** Which heading level to render — kept separate from `size` so visual scale and document outline don't have
      to match (a section can be visually small but still the correct h2 for screen readers). */
  level?: 1 | 2 | 3 | 4;
  /** `eyebrow` turns the heading into a section label: uppercase, muted, tracked. It is the treatment the sidebar's
      shelf group, the menu's sections and the task list already apply through their own stylesheets; a page that
      groups rows needs the same label, and four copies of it would be four places to forget. Use it for a heading
      that names a group, never for a page title. */
  variant?: "default" | "eyebrow";
  /** Keep the element in the accessibility tree and document outline but take it out of the picture. Screens whose
      design has no visible title (the shelf) still owe a screen-reader user an h1 naming the screen. */
  visuallyHidden?: boolean;
  /** Ellipsis instead of growing: for a heading in a row with something after it, where the text is a user's
      own label and its length must not move the control beside it. */
  truncate?: boolean;
}

export function Heading({ children, size = "22", level = 2, variant = "default", visuallyHidden, truncate }: HeadingProps) {
  const Tag = (`h${level}` as const) as ElementType;
  const classes = [
    styles.heading,
    ...(variant === "eyebrow" ? [styles.eyebrow] : []),
    ...(visuallyHidden ? [styles.srOnly] : []),
    ...(truncate ? [styles.truncate] : []),
  ].join(" ");
  return (
    // The eyebrow's own size lives in the class rather than inline: an inline fontSize would win over the stylesheet
    // and pin the label back to the 22px default.
    <Tag className={classes} style={variant === "eyebrow" ? undefined : { fontSize: `var(--font-size-${size})` }}>
      {children}
    </Tag>
  );
}
