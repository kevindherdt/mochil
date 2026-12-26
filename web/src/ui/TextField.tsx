// TextField — label + input (plan §4.3). Added because a real screen (login) needed a plain text/password
// field and nothing else in the control list fit.
//
// Two things a toolbar needs and a form does not: the label drawn *inside* the field (a caption above a search box
// costs a line of chrome for a word the placeholder already says), and an icon for what the field is for. Both are
// optional; a form field keeps its label above it.
import type { InputHTMLAttributes } from "react";
import { Icon, type IconName } from "./icons";
import styles from "./TextField.module.css";

export interface TextFieldProps extends InputHTMLAttributes<HTMLInputElement> {
  label: string;
  /** Draw the label inside the field as its placeholder-side caption instead of above it. */
  hideLabel?: boolean;
  /** A meaning glyph at the start of the field — "search" for the magnifier. */
  icon?: IconName | undefined;
}

export function TextField({ label, id, className, hideLabel = false, icon, ...rest }: TextFieldProps) {
  const inputId = id ?? `field-${label.replace(/\s+/g, "-").toLowerCase()}`;
  const inputClass = [styles.input, icon !== undefined ? styles.withIcon : "", className ?? ""].filter(Boolean).join(" ");
  return (
    <div className={styles.field}>
      <label className={hideLabel ? styles.srOnly : styles.label} htmlFor={inputId}>
        {label}
      </label>
      <div className={styles.box}>
        {icon !== undefined && <Icon name={icon} size="inline" className={styles.icon} />}
        <input id={inputId} className={inputClass} {...rest} />
      </div>
    </div>
  );
}
