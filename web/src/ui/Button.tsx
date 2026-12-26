// Button — primary/secondary variants (plan §4.3).
import type { ButtonHTMLAttributes } from "react";
import styles from "./Button.module.css";

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary";
  /** A toggle-style action that is currently running/on (e.g. the editor tool being run). */
  active?: boolean | undefined;
}

export function Button({ variant = "primary", active = false, className, ...rest }: ButtonProps) {
  const variantClass = variant === "primary" ? styles.primary : styles.secondary;
  const classes = [styles.button, variantClass, active ? styles.active : "", className ?? ""].filter(Boolean).join(" ");
  return <button className={classes} {...rest} />;
}
