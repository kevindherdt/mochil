// Page — the outer padding/width constraint every screen's content sits inside (plan §4.3).
import type { ReactNode } from "react";
import styles from "./Page.module.css";

export function Page({
  children,
  wide,
  fill,
  flush,
}: {
  children: ReactNode;
  wide?: boolean;
  fill?: boolean;
  /** No padding and no width cap — detail pages draw a full-bleed header and pad their own body. */
  flush?: boolean;
}) {
  const classes = [styles.page, wide ? styles.wide : "", fill ? styles.fill : "", flush ? styles.flush : ""]
    .filter(Boolean)
    .join(" ");
  return <div className={classes}>{children}</div>;
}
