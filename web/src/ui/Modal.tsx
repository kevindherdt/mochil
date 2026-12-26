// Modal — the shared dialog shell for the editor's panels: a scrim, a flat theme surface, a display-face title and
// description, and one focus-trapping shell (Radix Dialog) so every dialog closes on Escape, keeps focus inside and
// returns it to the control that opened it. Positioned `absolute` against the app shell's fixed viewport box (law
// L1: only shell/ pins to the viewport); the body fills the viewport and never scrolls.
import * as Dialog from "@radix-ui/react-dialog";
import { useRef, type ReactNode } from "react";
import { Text } from "./Text";
import styles from "./Modal.module.css";

export interface ModalProps {
  onClose: () => void;
  title: string;
  description?: string | undefined;
  /** sm = 460px, md = 560px, lg = 680px; responsive down to the viewport with a gutter. */
  size?: "sm" | "md" | "lg" | undefined;
  children: ReactNode;
}

export function Modal({ onClose, title, description, size = "sm", children }: ModalProps) {
  // Radix remembers its own `Dialog.Trigger`, but this shell is opened by ordinary buttons, so capture the focused
  // control at mount and give focus back on close. Captured during the first render, before FocusScope moves focus
  // into the dialog.
  const opener = useRef<HTMLElement | null>(
    typeof document !== "undefined" && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null,
  );
  return (
    <Dialog.Root open onOpenChange={(next) => (next ? undefined : onClose())}>
      <Dialog.Portal>
        <Dialog.Overlay className={styles.overlay} />
        <Dialog.Content
          className={`${styles.content} ${styles[size]}`}
          aria-describedby={undefined}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (opener.current !== null && opener.current !== document.body && opener.current.isConnected) {
              opener.current.focus();
            }
          }}
        >
          <div className={styles.head}>
            <Dialog.Title className={styles.title}>{title}</Dialog.Title>
            {description !== undefined && description !== "" && (
              <Text size="12" muted>
                {description}
              </Text>
            )}
          </div>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
