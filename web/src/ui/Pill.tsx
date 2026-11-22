// Pill — the one small tag a card is allowed below its cover (plan "Card anatomy").
import type { ReactNode } from "react";
import styles from "./Pill.module.css";

export function Pill({ children }: { children: ReactNode }) {
  return <span className={styles.pill}>{children}</span>;
}
