// AppShell — the only place that positions chrome (plan §3, §4.2). Picks PhoneShell or DesktopShell from
// useShellVariant and renders Dock/Sidebar + PlayerSlot around whatever screen the router gives it.
import type { ReactNode } from "react";
import { useVisibleViewport } from "../lib/useVisibleViewport";
import { useShellVariant } from "./ShellVariant";
import { Dock } from "./Dock";
import { Sidebar } from "./Sidebar";
import styles from "./AppShell.module.css";

export interface AppShellProps {
  /** The current screen, rendered by the router. */
  children: ReactNode;
  /** Lyana is conditional (legacy dock.js: without the module, the nav stays four places). */
  hermes?: boolean;
  /** The mini player / now-playing bar — a fixed slot (plan §5.6: "shell slots, not per-screen"). */
  player?: ReactNode;
}

export function AppShell({ children, hermes = false, player }: AppShellProps) {
  useVisibleViewport();
  const variant = useShellVariant();

  if (variant === "desktop") {
    return (
      <div className={styles.shell}>
        <div className={styles.sidebar}>
          <Sidebar hermes={hermes} />
        </div>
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
      <div className={styles.dock}>
        <Dock hermes={hermes} />
      </div>
    </div>
  );
}
