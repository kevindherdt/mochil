// Menu — a compact icon trigger with a small popover of choices.
//
// It carries MORE than one axis on purpose: the library header had a grouping menu (All books / Series / Authors)
// and a separate cover/list toggle, two icons that looked alike and did related things. Kevin: "combine the all
// books, series, authors menu together with the card/list view icon so we can reduce the icon and have more
// functions in it". So items may be grouped into sections, and any number of them may be checked — one for the
// browse mode, one for the layout.
//
// Deliberately tiny otherwise: no nesting, no icons inside items, closes on pick / outside click / Escape.
//
// The panel is bounded by the visible viewport (--vvh): a phone shelf picker can carry dozens of libraries, and
// without a height cap the tail ran past the bottom of the screen with no way to scroll to it. Per open, the
// panel measures the trigger and picks the side with more room, caps its height to that room (minus a token-sized
// edge margin) and becomes a scroll container; the checked item is brought into view. A short menu that fits is
// left exactly as it was.
import { useLayoutEffect, useEffect, useId, useRef, useState } from "react";
import type { CSSProperties, FocusEvent as ReactFocusEvent, MouseEvent as ReactMouseEvent } from "react";
import { createPortal } from "react-dom";
import { Icon, type IconName } from "./icons";
import { readVisibleHeight } from "./visibleHeight";
import { computeTooltipPosition, type TooltipPosition } from "./tooltipPosition";
import styles from "./Menu.module.css";

/** Matches the panel's own `--space-4` offset from the trigger and the `--space-8` edge inset (L3 tokens). */
const PANEL_GAP = 4;
const VIEWPORT_MARGIN = 8;
/** The tooltip sits the same 4px (`--space-4`) off the trigger, like its original CSS. */
const TOOLTIP_GAP = 4;

export interface MenuItem {
  id: string;
  label: string;
  /** Items sharing a section render under one small heading, with a rule between sections. */
  section?: string;
}

export interface MenuProps {
  items: MenuItem[];
  /** Every id that is currently selected — the menu shows a tick on each (a browse mode AND a layout). */
  activeIds?: string[];
  onSelect: (id: string) => void;
  /** A meaning from ui/icons. Without `text` it is the whole button, so `label` carries its accessible name. */
  icon: IconName;
  label: string;
  /** Shown beside the glyph — for menus where the current choice matters ("Books", "All books"). */
  text?: string;
  /** A muted label before `text` in the `option` variant ("Version" + "1080p WEB-DL"). */
  prefix?: string | undefined;
  /** `plain` is the quiet toolbar trigger; `filled` is the soft-fill icon button used in page headers;
   *  `option` is the bordered-free "Label Value" detail-page line trigger (no glyph). */
  variant?: "plain" | "filled" | "option";
  /**
   * Which edge the panel lines up with. `auto` (the default) picks it from where the trigger sits: a trigger in the
   * right half of the window opens leftwards, one in the left half opens rightwards, so the panel lands on screen
   * either way. It used to be anchored right always, which cut "Light Novels" down to "ovels" at the left edge; the
   * fix overcorrected and cut the library header's own menu at the right edge. `start`/`end` remain as overrides.
   */
  align?: "auto" | "start" | "end";
  /** Off while the thing it would start is already running: two jobs at once lose each other's progress. */
  disabled?: boolean;
  /** Reports when the choice panel opens or closes; existing menus that do not pass it behave exactly as before. */
  onOpenChange?: ((open: boolean) => void) | undefined;
  /** Reports the trigger's tooltip separately, for a parent chrome that stays visible while it shows. */
  onTooltipOpenChange?: ((open: boolean) => void) | undefined;
}

export function Menu({
  items,
  activeIds = [],
  onSelect,
  icon,
  label,
  text,
  prefix,
  variant = "plain",
  align = "auto",
  disabled = false,
  onOpenChange,
  onTooltipOpenChange,
}: MenuProps) {
  const [tipOpen, setTipOpen] = useState(false);
  const [tipPos, setTipPos] = useState<TooltipPosition | null>(null);
  const [portalTarget, setPortalTarget] = useState<Element | null>(null);
  const [open, setOpen] = useState(false);
  // Decided from the trigger's own position when the panel opens: there is no layout to measure before that, and
  // measuring after opening would show the panel on the wrong side for a frame.
  const [reversed, setReversed] = useState(false);
  const [placement, setPlacement] = useState<"below" | "above">("below");
  const [maxHeight, setMaxHeight] = useState<number | undefined>(undefined);
  const [scrollable, setScrollable] = useState(false);
  const wrap = useRef<HTMLSpanElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const tipRef = useRef<HTMLSpanElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const panelId = useId();
  const tipId = useId();

  const onOpenChangeRef = useRef(onOpenChange);
  const onTooltipOpenChangeRef = useRef(onTooltipOpenChange);
  const reportedOpen = useRef(false);
  const reportedTipOpen = useRef(false);
  useEffect(() => {
    onOpenChangeRef.current = onOpenChange;
    onTooltipOpenChangeRef.current = onTooltipOpenChange;
  });

  // Report state transitions to an owner that opts in. The refs keep this from firing on a callback identity
  // change, and the unmount cleanup releases a hold if the menu disappears while open.
  useEffect(() => {
    if (reportedOpen.current === open) return;
    reportedOpen.current = open;
    onOpenChangeRef.current?.(open);
  }, [open]);
  useEffect(() => {
    if (reportedTipOpen.current === tipOpen) return;
    reportedTipOpen.current = tipOpen;
    onTooltipOpenChangeRef.current?.(tipOpen);
  }, [tipOpen]);
  useEffect(
    () => () => {
      if (reportedOpen.current) {
        reportedOpen.current = false;
        onOpenChangeRef.current?.(false);
      }
      if (reportedTipOpen.current) {
        reportedTipOpen.current = false;
        onTooltipOpenChangeRef.current?.(false);
      }
    },
    [],
  );

  function showTip(target: Element) {
    // Tooltips inside a modal dialog stay inside it: Radix marks everything outside the dialog
    // aria-hidden, so a tooltip on <body> would lose its description while the sheet is open.
    setPortalTarget(target.closest('[role="dialog"]') ?? document.body);
    setTipOpen(true);
  }

  function hideTip() {
    setTipOpen(false);
    setTipPos(null);
  }

  function placeTip() {
    const button = triggerRef.current;
    const tip = tipRef.current;
    if (button === null || tip === null) return;
    const next = computeTooltipPosition(button.getBoundingClientRect(), tip, TOOLTIP_GAP);
    setTipPos((current) => {
      if (current !== null && current.left === next.left && current.top === next.top && current.placement === next.placement) {
        return current;
      }
      return next;
    });
  }

  // The header sits 16px from the top of the shell's overflow-hidden viewport, so a tooltip
  // painted inside the trigger is cut in half. Portaling it out and placing it against the
  // visible bounds keeps it legible on hover and keyboard focus, flipping below when needed.
  useLayoutEffect(() => {
    if (!tipOpen) return undefined;
    placeTip();
    window.addEventListener("scroll", placeTip, true);
    window.addEventListener("resize", placeTip);
    return () => {
      window.removeEventListener("scroll", placeTip, true);
      window.removeEventListener("resize", placeTip);
    };
  }, [tipOpen]);

  /** Close after Escape or a choice: return focus to the trigger only if it was lost with the panel (not when the
   *  person deliberately moved focus somewhere else while the menu was open). */
  function closeAndReturnFocus() {
    const active = document.activeElement;
    const activeInMenu =
      active === null ||
      active === document.body ||
      active === document.documentElement ||
      wrap.current?.contains(active) === true;
    setOpen(false);
    if (activeInMenu) triggerRef.current?.focus();
  }

  // Measured per open (and on every viewport resize while open) so the panel stays inside the visible screen.
  // The natural content height is the larger of the rendered box and scrollHeight: once capped, the box is the
  // cap and scrollHeight still reports the full list, so a later resize recomputes from the real content.
  useLayoutEffect(() => {
    if (!open) return undefined;
    const wrapEl = wrap.current;
    const panelEl = panel.current;
    if (wrapEl === null || panelEl === null) return undefined;
    function reposition() {
      const trigger = wrapEl!.getBoundingClientRect();
      const box = panelEl!.getBoundingClientRect();
      const natural = Math.max(box.height, panelEl!.scrollHeight);
      const visible = readVisibleHeight();
      if (visible <= 0) {
        setPlacement("below");
        setMaxHeight(undefined);
        setScrollable(false);
        return;
      }
      const below = visible - trigger.bottom - PANEL_GAP - VIEWPORT_MARGIN;
      const above = trigger.top - PANEL_GAP - VIEWPORT_MARGIN;
      const openAbove = above > below;
      const room = Math.max(0, Math.floor(openAbove ? above : below));
      const overflows = natural > room;
      setPlacement(openAbove ? "above" : "below");
      setMaxHeight(overflows ? room : undefined);
      setScrollable(overflows);
    }
    reposition();
    window.addEventListener("resize", reposition);
    return () => window.removeEventListener("resize", reposition);
  }, [open, items.length]);

  // After the cap is in the DOM, bring the current choice into the visible part of the scroller.
  useLayoutEffect(() => {
    if (!open || !scrollable) return;
    const active = panel.current?.querySelector<HTMLElement>('[aria-checked="true"]');
    if (active !== null && active !== undefined && typeof active.scrollIntoView === "function") {
      active.scrollIntoView({ block: "nearest" });
    }
  }, [open, scrollable, placement, maxHeight]);

  useEffect(() => {
    if (!open) return;
    function onDocumentClick(event: MouseEvent) {
      if (!wrap.current?.contains(event.target as Node)) setOpen(false);
    }
    function onKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        // The menu owns Escape while open: close it without letting a page-level shortcut (the player's Escape
        // backs out) also fire.
        event.stopPropagation();
        closeAndReturnFocus();
      }
    }
    document.addEventListener("mousedown", onDocumentClick);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDocumentClick);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  // Section headings, derived without mutating anything: a heading is shown on the first item of its section.
  const rows = items.map((item, index) => ({
    item,
    heading: item.section !== undefined && item.section !== items[index - 1]?.section ? item.section : undefined,
  }));

  const tipStyle: CSSProperties | undefined =
    tipPos === null
      ? { left: 0, top: 0, visibility: "hidden" }
      : {
          left: tipPos.left,
          top: tipPos.top,
          transform: tipPos.placement === "top" ? "translate(-50%, -100%)" : "translate(-50%, 0)",
        };

  return (
    <span className={styles.wrap} ref={wrap}>
      <button
        ref={triggerRef}
        type="button"
        className={
          variant === "filled"
            ? `${styles.trigger} ${styles.filled}`
            : variant === "option"
              ? `${styles.trigger} ${styles.option}`
              : styles.trigger
        }
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        aria-describedby={tipOpen ? tipId : undefined}
        disabled={disabled}
        onMouseEnter={(event: ReactMouseEvent<HTMLButtonElement>) => showTip(event.currentTarget)}
        onMouseLeave={hideTip}
        onFocus={(event: ReactFocusEvent<HTMLButtonElement>) => showTip(event.currentTarget)}
        onBlur={hideTip}
        onKeyDown={(event) => {
          if (event.key === "Escape") hideTip();
        }}
        onClick={() => {
          if (disabled) return;
          const rect = wrap.current?.getBoundingClientRect();
          if (rect !== undefined && !open) {
            setReversed(rect.left > window.innerWidth / 2);
            // Start each open clean; the layout effect measures the panel before it paints.
            setPlacement("below");
            setMaxHeight(undefined);
            setScrollable(false);
          }
          setOpen((value) => !value);
        }}
      >
        {variant === "option" ? (
          <>
            {prefix !== undefined && <span className={styles.prefix}>{prefix}</span>}
            {text !== undefined && <span className={styles.value}>{text}</span>}
            <Icon name="expanded" size="inline" className={styles.chevron} />
          </>
        ) : (
          <>
            <Icon name={icon} size="inline" />
            {text !== undefined && <span className={styles.text}>{text}</span>}
            {text !== undefined && <Icon name="expanded" size="inline" className={styles.chevron} />}
          </>
        )}
        {tipOpen &&
          portalTarget !== null &&
          createPortal(
            <span ref={tipRef} role="tooltip" id={tipId} className={styles.tooltip} style={tipStyle}>
              {label}
            </span>,
            portalTarget,
          )}
      </button>
      {open && (
        <div
          ref={panel}
          className={[
            styles.panel,
            align === "end" || (align === "auto" && reversed) ? styles.panelEnd : "",
            placement === "above" ? styles.panelAbove : "",
            scrollable ? styles.scrollable : "",
          ]
            .filter(Boolean)
            .join(" ")}
          id={panelId}
          role="menu"
          style={maxHeight === undefined ? undefined : { maxHeight: `${maxHeight}px` }}
        >
          {rows.map(({ item, heading }) => {
            const active = activeIds.includes(item.id);
            return (
              <div key={item.id}>
                {heading !== undefined && <p className={styles.section}>{heading}</p>}
                <button
                  type="button"
                  role="menuitemradio"
                  aria-checked={active}
                  className={active ? `${styles.item} ${styles.active}` : styles.item}
                  onClick={() => {
                    onSelect(item.id);
                    closeAndReturnFocus();
                  }}
                >
                  <span>{item.label}</span>
                  {active && <Icon name="check" size="inline" />}
                </button>
              </div>
            );
          })}
        </div>
      )}
    </span>
  );
}
