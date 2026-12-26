// ui/ContextMenu.tsx — the panel a vault row opens on right-click (or on its own "…" button, which is the only way
// to reach it with a finger). Views position it with viewport coordinates because a right-click has no trigger
// element to hang a popover from; ui/Menu stays the anchored, click-to-open one.
//
// It closes on Escape, on the next press outside it, and on scroll or resize — a panel pinned to coordinates that
// stays put while the page moves under it points at the wrong row.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { readVisibleHeight } from "./visibleHeight";
import styles from "./ContextMenu.module.css";

export interface ContextMenuItem {
  id: string;
  label: string;
  icon?: ReactNode;
  /** Destructive: painted in the error colour, so "Delete" never reads like "Rename". */
  danger?: boolean;
  disabled?: boolean;
  /** Rows sharing a heading sit together below it, after a rule. */
  section?: string;
}

/** Where the menu was asked for, and what it may do to that row. */
export interface ContextMenuRequest {
  x: number;
  y: number;
  /** Name of the row the menu belongs to, shown above the choices. */
  title?: string;
  items: ContextMenuItem[];
}

const PANEL_WIDTH = 224;

interface ContextMenuProps {
  /** The positioned element the menu lives inside. Coordinates arrive as client coordinates (a right-click knows
   *  nothing else) and are rebased onto it here, so the panel scrolls with the page it belongs to. */
  container: RefObject<HTMLElement | null>;
  request: ContextMenuRequest;
  onSelect: (id: string) => void;
  onClose: () => void;
}

export function ContextMenu({ container, request, onSelect, onClose }: ContextMenuProps) {
  const panel = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    // Capture phase: a row's own handler would otherwise re-open the menu it is meant to close.
    const onPointerDown = (event: PointerEvent) => {
      if (panel.current !== null && event.target instanceof Node && panel.current.contains(event.target)) return;
      onClose();
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.stopPropagation();
        onClose();
        return;
      }
      if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
      const buttons = Array.from(panel.current?.querySelectorAll("button") ?? []);
      if (buttons.length === 0) return;
      event.preventDefault();
      const index = buttons.findIndex((button) => button === document.activeElement);
      const step = event.key === "ArrowDown" ? 1 : -1;
      const next = buttons[(index + step + buttons.length) % buttons.length];
      next?.focus();
    };
    const onResize = () => onClose();
    // A scroll inside the capped panel itself must not close it, or its hidden items could never be reached.
    const onScroll = (event: Event) => {
      if (panel.current !== null && event.target instanceof Node && panel.current.contains(event.target)) return;
      onClose();
    };
    document.addEventListener("pointerdown", onPointerDown, true);
    document.addEventListener("keydown", onKeyDown, true);
    window.addEventListener("resize", onResize);
    window.addEventListener("scroll", onScroll, true);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown, true);
      document.removeEventListener("keydown", onKeyDown, true);
      window.removeEventListener("resize", onResize);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [onClose]);

  // Clamped before the first paint: a menu opened at the right edge of the page must not hang off it. The page
  // scrolls with the view; it is positioned inside the view's own container (law L1: only shell/ positions the viewport).
  const bounds = container.current?.getBoundingClientRect();
  const width = bounds?.width ?? PANEL_WIDTH + 16;
  const left = Math.max(8, Math.min(request.x - (bounds?.left ?? 0), width - PANEL_WIDTH - 8));
  const top = Math.max(8, request.y - (bounds?.top ?? 0));
  // A row near the bottom of the screen opens a menu that does not fit under it, and the only way to reach those
  // items — scrolling — is what closes the menu. Measuring before paint lets the panel move up instead, so the
  // whole menu is on screen where it was asked for.
  const [lift, setLift] = useState(0);
  // An unusually long action list is capped to the visible height and scrolls inside the panel, the same way
  // Menu bounds a long shelf list; ordinary short menus are untouched (maxHeight stays undefined).
  const [maxHeight, setMaxHeight] = useState<number | undefined>(undefined);
  useLayoutEffect(() => {
    const node = panel.current;
    const panelBox = node?.getBoundingClientRect();
    if (node === null || node === undefined || panelBox === undefined) return;
    const visible = readVisibleHeight();
    if (visible <= 0) return;
    const cap = Math.max(0, visible - 16);
    const natural = Math.max(panelBox.height, node.scrollHeight);
    setMaxHeight(natural > cap ? cap : undefined);
    const bottom = panelBox.bottom - lift; // the un-lifted position this request asked for
    const overflow = bottom - visible + 8;
    setLift(overflow > 0 ? Math.min(overflow, top - 8) : 0);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- remeasuring is per request, not per lift
  }, [request]);

  return (
    <div
      ref={panel}
      role="menu"
      aria-label={request.title ?? "Actions"}
      className={maxHeight === undefined ? styles.panel : `${styles.panel} ${styles.scrollable}`}
      style={{
        left,
        top: top - lift,
        width: PANEL_WIDTH,
        ...(maxHeight === undefined ? {} : { maxHeight: `${maxHeight}px` }),
      }}
    >
      {request.title === undefined ? null : <span className={styles.heading}>{request.title}</span>}
      {request.items.map((item, index) => {
        // A heading belongs to the first row of its section and to no other: comparing against the previous row
        // keeps the render pure (no running counter captured across items).
        const previous = request.items[index - 1];
        const heading = item.section !== undefined && item.section !== previous?.section ? item.section : undefined;
        return (
          <div key={item.id}>
            {heading === undefined ? null : <div className={styles.section}>{heading}</div>}
            <button
              type="button"
              role="menuitem"
              disabled={item.disabled ?? false}
              className={`${styles.item} ${item.danger === true ? styles.danger : ""}`}
              onClick={() => onSelect(item.id)}
            >
              {item.icon === undefined ? null : <span className={styles.glyph}>{item.icon}</span>}
              {item.label}
            </button>
          </div>
        );
      })}
    </div>
  );
}
