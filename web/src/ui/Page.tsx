// Page — the outer padding/width constraint every screen's content sits inside (plan §4.3).
import type { ReactNode } from "react";
import styles from "./Page.module.css";

export function Page({ children, wide }: { children: ReactNode; wide?: boolean }) {
  return <div className={wide ? `${styles.page} ${styles.wide}` : styles.page}>{children}</div>;
}
