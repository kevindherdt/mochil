// PageTitle — the large display-face page title (24 Dec 2026 direction). Screens use this instead of styling an
// h1 themselves; `trailing` puts a title-attached control (the phone shelf chevron) on the same line without
// stealing the heading's accessible name.
import type { ReactNode } from "react";
import styles from "./PageTitle.module.css";

export interface PageTitleProps {
  children: ReactNode;
  /** Muted secondary word beside the title (e.g. a video shelf's "Movies"/"Shows"), part of the same heading. */
  label?: string | undefined;
  /** Ellipsis instead of wrapping when the title shares a row with controls. */
  truncate?: boolean;
  /** A control attached to the title itself, such as the phone shelf-switcher chevron. */
  trailing?: ReactNode;
}

export function PageTitle({ children, label, truncate = false, trailing }: PageTitleProps) {
  return (
    <div className={styles.wrap}>
      <div className={styles.row}>
        <h1 className={truncate ? `${styles.title} ${styles.truncate}` : styles.title}>
          {children}
          {label !== undefined && (
            <>
              {" "}
              <span className={styles.label}>{label}</span>
            </>
          )}
        </h1>
        {trailing}
      </div>
    </div>
  );
}
