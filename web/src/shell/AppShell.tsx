// AppShell — the only place that positions chrome (plan §3, §4.2). Picks PhoneShell or DesktopShell from
// useShellVariant and renders the Dock/Sidebar + PlayerSlot around whatever screen the router gives it.
import type { ReactNode } from "react";
import { useVisibleViewport } from "../lib/useVisibleViewport";
import { useShellVariant } from "./ShellVariant";
import styles from "./AppShell.module.css";

export interface AppShellProps {
  /** The current screen, rendered by the router. */
  children: ReactNode;
  /** The dock (phone) / sidebar (desktop) navigation — a fixed slot, not owned by any screen. */
  nav: ReactNode;
  /** The mini player / now-playing bar — a fixed slot (plan §5.6: "shell slots, not per-screen"). */
  player?: ReactNode;
}

export function AppShell({ children, nav, player }: AppShellProps) {
  useVisibleViewport();
  const variant = useShellVariant();

  if (variant === "desktop") {
    return (
      <div className={styles.shell}>
        <div className={styles.sidebar}>{nav}</div>
        <div className={styles.desktopMain}>
          <main className={styles.main}>{children}</main>
          {player}
        </div>
      </div>
    );
  }

  return (
    <div className={styles.shell}>
      <main className={styles.main}>{children}</main>
      {player}
      <div className={styles.dock}>{nav}</div>
    </div>
  );
}
