// Composer — a message input with a send button (plan ui-overhaul-plan.md §B4 "composer with +, field, mic").
// Ships field + send only: `+` (attachments) and the mic (voice input) are real gaps, not faked buttons — Lyana's
// `/api/hermes/chat` protocol and narration pipeline do not have an attachment or dictation path wired on the
// /next side yet, and a disabled-looking icon that does nothing is worse than one that isn't there (Kevin's own
// standing rule: "AI appears only where it does something"). Add them here, in this one place, once those exist.
import { Send } from "lucide-react";
import styles from "./Composer.module.css";

export interface ComposerProps {
  value: string;
  onChange: (value: string) => void;
  onSend: () => void;
  disabled?: boolean;
  placeholder?: string;
}

export function Composer({ value, onChange, onSend, disabled = false, placeholder = "Message" }: ComposerProps) {
  return (
    <form
      className={styles.row}
      onSubmit={(event) => {
        event.preventDefault();
        onSend();
      }}
    >
      <input
        className={styles.input}
        value={value}
        placeholder={placeholder}
        aria-label={placeholder}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
      />
      <button type="submit" className={styles.send} aria-label="Send" disabled={disabled || value.trim() === ""}>
        <Send size={16} />
      </button>
    </form>
  );
}
