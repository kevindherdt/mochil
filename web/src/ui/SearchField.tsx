// SearchField — the compact search input a header reveals when its search button is pressed. Uncontrolled by
// default (`defaultValue` + `onChange`) because the screen debounces the value before it becomes a query.
import { Search } from "lucide-react";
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
}

export function SearchField({ value, onChange, placeholder = "Search", autoFocus = false }: SearchFieldProps) {
  return (
    <div className={styles.wrap}>
      <Search size={15} aria-hidden="true" />
      <input
        className={styles.input}
        type="search"
        value={value}
        placeholder={placeholder}
        aria-label={placeholder}
        autoFocus={autoFocus}
        onChange={(event) => onChange(event.target.value)}
      />
    </div>
  );
}
