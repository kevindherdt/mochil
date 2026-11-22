// Select — a native <select> wearing the design system (plan §4.3 controls list). One control, no popover JS,
// and the platform's own picker on a phone is what a reader expects. Sized to sit in PillRow's trailing slot.
import type { SelectHTMLAttributes } from "react";
import styles from "./Select.module.css";

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, "children"> {
  options: SelectOption[];
  /** Required: this control has no visible label, so the accessible name has to come from somewhere. */
  label: string;
}

export function Select({ options, label, className, ...rest }: SelectProps) {
  return (
    <span className={styles.wrap}>
      <select aria-label={label} className={className ? `${styles.select} ${className}` : styles.select} {...rest}>
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      <span className={styles.chevron} aria-hidden="true" />
    </span>
  );
}
