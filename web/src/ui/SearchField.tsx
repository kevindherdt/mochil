// SearchField — the soft-fill search input. The screen debounces the value before it becomes a query.
import { Icon } from "./icons";
import styles from "./SearchField.module.css";

export interface SearchFieldProps {
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  /** Focus on mount. Off by default, and it must stay that way: this field used to mount only when the search
      button was pressed, so "focus on mount" meant "the user asked for search". The field is always-on now
      (step 2 removed the toggle), so the same default turned into focus theft — arriving at a library from
      Discover opened the phone keyboard with nothing pressed. Opt in only where the user really did ask. */
  autoFocus?: boolean;
  /** Called when Escape is pressed in the field, so a collapsible phone search can close without losing its text. */
  onEscape?: (() => void) | undefined;
}

export function SearchField({ value, onChange, placeholder = "Search", autoFocus = false, onEscape }: SearchFieldProps) {
  return (
    <div className={styles.wrap}>
      <Icon name="search" size="inline" />
      <input
        className={styles.input}
        type="search"
        value={value}
        placeholder={placeholder}
        aria-label={placeholder}
        autoFocus={autoFocus}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            onEscape?.();
          }
        }}
      />
    </div>
  );
}
