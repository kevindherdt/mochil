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
  /** Extra class for a caller that needs to truncate or position this text in its row. */
  className?: string | undefined;
}

export function Text({ children, size = "14", muted, tone = "default", as: Tag = "p", className }: TextProps) {
  const classes = [styles.text];
  if (muted) classes.push(styles.muted);
  if (tone === "error") classes.push(styles.error);
  if (tone === "warning") classes.push(styles.warning);
  if (className !== undefined) classes.push(className);
  return (
    <Tag className={classes.join(" ")} style={{ fontSize: `var(--font-size-${size})` }}>
      {children}
    </Tag>
  );
}

export interface HeadingProps {
  children: ReactNode;
  /** Rank decides scale. A heading's size used to be a free `size` prop defaulting to 22, so every screen that
      wanted a different look passed a different number — five page titles ended up at four sizes (19 at 22, Import
      at 26, Notes and AI at 18), and all 22 section headings had to spell `size="16"` to escape the default. The
      ladder below is the whole scale: h1 22, h2 16, h3 14, h4 13. Pass `size` only for a documented exception (a
      modal's own title, a self-documenting showcase); anything else is drift, and there is one place to change it. */
  level?: 1 | 2 | 3 | 4;
  /** The escape hatch, for the two surfaces that are not page chrome: a modal's own title (a dialog is its own
      surface and its rank says nothing about the page behind it), and a showcase that documents itself. Every app
      screen must let `level` decide — grepping for this prop should only ever find those. */
  size?: FontSizeKey;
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
  /** Muted secondary word beside the heading (e.g. a video shelf's "Movies"/"Shows" type), part of the same
      heading element so the title still reads as one phrase. */
  label?: string | undefined;
}

/** The type ladder, by rank and nothing else. One place decides how big a page title is, which is the point: the
    sizes used to be chosen per screen and four of them disagreed. */
const HEADING_SIZE: Record<1 | 2 | 3 | 4, FontSizeKey> = { 1: "22", 2: "16", 3: "14", 4: "13" };

export function Heading({ children, level = 2, size, variant = "default", visuallyHidden, truncate, label }: HeadingProps) {
  const Tag = (`h${level}` as const) as ElementType;
  const classes = [
    styles.heading,
    ...(variant === "eyebrow" ? [styles.eyebrow] : []),
    ...(visuallyHidden ? [styles.srOnly] : []),
    ...(truncate ? [styles.truncate] : []),
  ].join(" ");
  const resolved = size ?? HEADING_SIZE[level];
  return (
    // The eyebrow's own size lives in the class rather than inline: an inline fontSize would win over the stylesheet
    // and pin the label back to the h2 default.
    <Tag className={classes} style={variant === "eyebrow" ? undefined : { fontSize: `var(--font-size-${resolved})` }}>
      {children}
      {label !== undefined && (
        <>
          {" "}
          <span className={styles.label}>{label}</span>
        </>
      )}
    </Tag>
  );
}
