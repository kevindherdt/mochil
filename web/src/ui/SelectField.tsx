// SelectField — label + native select, the same shape as TextField (label above, one control with a focus ring).
// Screens and dialogs pick from a small list without painting their own bordered `<select>` inline.
import type { ReactNode, SelectHTMLAttributes } from "react";
import styles from "./SelectField.module.css";

export interface SelectFieldProps extends SelectHTMLAttributes<HTMLSelectElement> {
  label: string;
  children: ReactNode;
}

export function SelectField({ label, id, className, children, ...rest }: SelectFieldProps) {
  const selectId = id ?? `field-${label.replace(/\s+/g, "-").toLowerCase()}`;
  const selectClass = className ? `${styles.select} ${className}` : styles.select;
  return (
    <div className={styles.field}>
      <label className={styles.label} htmlFor={selectId}>
        {label}
      </label>
      <select id={selectId} className={selectClass} {...rest}>
        {children}
      </select>
    </div>
  );
}
