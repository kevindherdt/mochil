// IconButton — the one label-less control. `label` is required: it is the accessible name,
// and the tooltip shown on hover and keyboard focus. The tooltip is pointer-transparent and
// closes on Escape; it ports out of the button (into the nearest dialog, else <body>) and is
// positioned from the trigger's rect, so an overflow-hidden card or scrollable sheet cannot
// clip it. It stays `position: absolute` inside the portal host: the app shell fills the
// document (html/body never scroll) and a dialog's own visible box bounds its placement, so
// no fixed-position exception to law L1 is needed. Looks: plain (quiet until hover), filled
// (soft fill), danger (error ink) and primary (round accent fill with an optional progress
// ring). Every control has a 44px touch area.
import { useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import type { CSSProperties, FocusEvent, KeyboardEvent, MouseEvent, Ref } from "react";
import { Icon, type IconName, type IconSize } from "./icons";
import { computeTooltipPosition, type TooltipPosition } from "./tooltipPosition";
import styles from "./IconButton.module.css";

export type IconButtonVariant = "plain" | "filled" | "danger" | "primary";

const TOOLTIP_GAP = 8;

export interface IconButtonProps {
  /** A meaning from ui/icons — never a library glyph. */
  icon: IconName;
  /** The accessible name, and the default tooltip text. */
  label: string;
  /** Override the tooltip when the short accessible name needs more words on hover. */
  tooltip?: string | undefined;
  variant?: IconButtonVariant | undefined;
  size?: IconSize | undefined;
  active?: boolean | undefined;
  /** Toggle buttons announce both states (`true`/`false`); passive active buttons omit aria-pressed. */
  pressed?: boolean | undefined;
  /** Disclosure toggles announce whether the panel they open is showing (`aria-expanded`). */
  expanded?: boolean | undefined;
  /** The panel a disclosure toggle opens (`aria-controls`). */
  controls?: string | undefined;
  disabled?: boolean | undefined;
  /** Shows a spinner and disables the control while an action is in flight. */
  busy?: boolean | undefined;
  /** Solid fill for a state glyph such as a saved bookmark or star. */
  filled?: boolean | undefined;
  /** Visual size of an inline overlay control, keeping the 44px hit area around it. */
  compact?: boolean | undefined;
  /** 0–1; draws a progress ring around a round primary button. */
  progress?: number | undefined;
  /** A short fact drawn with the glyph, such as the seconds on a media skip control. */
  badge?: string | undefined;
  /** Renders a link with the same look and tooltip instead of a button (e.g. Read / Download). */
  href?: string | undefined;
  /** The detail header's larger round primary action (56px); the hit area grows with it. */
  large?: boolean | undefined;
  className?: string | undefined;
  style?: CSSProperties | undefined;
  ref?: Ref<HTMLElement> | undefined;
  onClick?: ((event: MouseEvent<HTMLElement>) => void) | undefined;
}

export function IconButton({
  icon,
  label,
  tooltip,
  variant = "plain",
  size = "control",
  active = false,
  pressed,
  expanded,
  controls,
  disabled = false,
  busy = false,
  filled = false,
  compact = false,
  badge,
  progress,
  href,
  large = false,
  className,
  style,
  ref,
  onClick,
}: IconButtonProps) {
  const [tipOpen, setTipOpen] = useState(false);
  const [tipPos, setTipPos] = useState<TooltipPosition | null>(null);
  const [portalTarget, setPortalTarget] = useState<Element | null>(null);
  const tipId = useId();
  const buttonRef = useRef<HTMLElement | null>(null);
  const tipRef = useRef<HTMLSpanElement | null>(null);
  const inactive = disabled || busy;
  const classes = [
    styles.button,
    styles[variant],
    active ? styles.active : "",
    compact ? styles.compact : "",
    large ? styles.large : "",
    badge !== undefined ? styles.hasBadge : "",
    className ?? "",
  ]
    .filter(Boolean)
    .join(" ");
  const percent = progress === undefined ? undefined : Math.max(0, Math.min(1, progress));
  const radius = 21;
  const circumference = 2 * Math.PI * radius;

  function assignButtonRef(node: HTMLElement | null) {
    buttonRef.current = node;
    if (typeof ref === "function") ref(node);
    else if (ref && typeof ref === "object") ref.current = node;
  }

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
    const button = buttonRef.current;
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

  // Position the portaled tooltip from the trigger's rect after it mounts, and keep it
  // anchored while the page scrolls or resizes. A clipped ancestor (an overflow-hidden
  // cover, a scrolling settings sheet) cannot reach it: it is outside the button's tree.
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

  const tipStyle: CSSProperties | undefined =
    tipPos === null
      ? { left: 0, top: 0, visibility: "hidden" }
      : {
          left: tipPos.left,
          top: tipPos.top,
          transform: tipPos.placement === "top" ? "translate(-50%, -100%)" : "translate(-50%, 0)",
        };

  const tipNode =
    tipOpen &&
    portalTarget !== null &&
    createPortal(
      <span ref={tipRef} role="tooltip" id={tipId} className={styles.tooltip} style={tipStyle}>
        {tooltip ?? label}
      </span>,
      portalTarget,
    );

  const inner = (
    <>
      {busy ? <Icon name="busy" size={size} className={styles.spin} /> : <Icon name={icon} size={size} filled={filled} />}
      {badge !== undefined && !busy && (
        <span className={styles.badge} aria-hidden="true">
          {badge}
        </span>
      )}
      {percent !== undefined && variant === "primary" && (
        <svg className={styles.ring} viewBox="0 0 46 46" aria-hidden="true" focusable="false">
          <circle className={styles.ringTrack} cx="23" cy="23" r={radius} />
          <circle
            className={styles.ringFill}
            cx="23"
            cy="23"
            r={radius}
            strokeDasharray={circumference}
            strokeDashoffset={circumference * (1 - percent)}
          />
        </svg>
      )}
      {tipNode}
    </>
  );

  const interactions = {
    onMouseEnter: (event: MouseEvent<HTMLElement>) => showTip(event.currentTarget),
    onMouseLeave: hideTip,
    onFocus: (event: FocusEvent<HTMLElement>) => showTip(event.currentTarget),
    onBlur: hideTip,
    onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
      if (event.key === "Escape") {
        event.stopPropagation();
        hideTip();
      }
    },
  };

  if (href !== undefined) {
    return (
      <a
        ref={assignButtonRef}
        href={href}
        aria-label={label}
        aria-describedby={tipOpen ? tipId : undefined}
        aria-disabled={inactive || undefined}
        className={classes}
        style={style}
        onClick={(event) => {
          event.stopPropagation();
          if (inactive) {
            event.preventDefault();
            return;
          }
          onClick?.(event);
        }}
        {...interactions}
      >
        {inner}
      </a>
    );
  }

  return (
    <button
      ref={assignButtonRef}
      type="button"
      aria-label={label}
      aria-describedby={tipOpen ? tipId : undefined}
      aria-pressed={pressed ?? (expanded === undefined && active ? true : undefined)}
      aria-expanded={expanded}
      aria-controls={controls}
      aria-busy={busy || undefined}
      disabled={inactive}
      className={classes}
      style={style}
      onClick={(event) => {
        // Nested controls inside a clickable card must not also open the card.
        event.stopPropagation();
        if (inactive) return;
        onClick?.(event);
      }}
      {...interactions}
    >
      {inner}
    </button>
  );
}
