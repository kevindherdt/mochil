// Menu — a compact icon trigger with a small popover of choices. Built for the library's browse-by control: the
// mock-ups end the media row with one small square button, and a wide labelled select there squeezed the library
// pills down to a sliced stub on a 390px phone.
//
// Deliberately tiny: no nesting, no icons inside items, closes on pick / outside click / Escape. If a menu ever
// needs submenus it should be a different component rather than this one growing.
import { useEffect, useId, useRef, useState, type ComponentType } from "react";
import styles from "./Menu.module.css";

export interface MenuItem {
  id: string;
  label: string;
}

export interface MenuProps {
  items: MenuItem[];
  activeId?: string | undefined;
  onSelect: (id: string) => void;
  /** The trigger's glyph. It has no visible text, so `label` is required as its accessible name. */
  icon: ComponentType<{ size?: number }>;
  label: string;
}

export function Menu({ items, activeId, onSelect, icon: Icon, label }: MenuProps) {
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLSpanElement>(null);
  const panelId = useId();

  useEffect(() => {
    if (!open) return;
    function onDocumentClick(event: MouseEvent) {
      if (!wrap.current?.contains(event.target as Node)) setOpen(false);
    }
    function onKey(event: KeyboardEvent) {
      if (event.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onDocumentClick);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDocumentClick);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <span className={styles.wrap} ref={wrap}>
      <button
        type="button"
        className={styles.trigger}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => setOpen((value) => !value)}
      >
        <Icon size={16} />
      </button>
      {open && (
        <div className={styles.panel} id={panelId} role="menu">
          {items.map((item) => {
            const active = item.id === activeId;
            return (
              <button
                key={item.id}
                type="button"
                role="menuitemradio"
                aria-checked={active}
                className={active ? `${styles.item} ${styles.active}` : styles.item}
                onClick={() => {
                  onSelect(item.id);
                  setOpen(false);
                }}
              >
                <span>{item.label}</span>
                {active && <span aria-hidden="true">✓</span>}
              </button>
            );
          })}
        </div>
      )}
    </span>
  );
}
