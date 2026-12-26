// tooltipPosition — viewport-bounded placement shared by IconButton and Menu.
//
// A tooltip is portaled out of clipping ancestors (an overflow-hidden cover, a scrolling sheet, the shell) and
// positioned from the trigger's rect. It prefers above, flips below when there is no room above, clamps its
// horizontal centre inside the visible bounds, and converts viewport coordinates to its real containing block.
import { readVisibleHeight } from "./visibleHeight";

export const TOOLTIP_VIEWPORT_MARGIN = 8;

export interface TooltipPosition {
  left: number;
  top: number;
  placement: "top" | "bottom";
}

// The containing block of the absolutely positioned tooltip: its `offsetParent` in a real
// browser, or the nearest ancestor whose computed position is not static where layout is
// absent (jsdom). Null means the document/initial containing block (a <body> portal).
export function containingBlock(tip: HTMLElement): HTMLElement | null {
  const offset = tip.offsetParent;
  if (offset instanceof HTMLElement && offset !== document.body && offset !== document.documentElement) {
    return offset;
  }
  let node = tip.parentElement;
  while (node !== null && node !== document.body && node !== document.documentElement) {
    const position = window.getComputedStyle(node).position;
    if (position !== "" && position !== "static") return node;
    node = node.parentElement;
  }
  return null;
}

/** Compute the tooltip's position relative to its containing block, with `gap` px from the trigger. */
export function computeTooltipPosition(trigger: DOMRect, tip: HTMLElement, gap: number): TooltipPosition {
  const box = tip.getBoundingClientRect();
  const tipWidth = box.width;
  const tipHeight = box.height;
  const host = tip.parentElement ?? document.body;
  const onBody = host === document.body;
  const hostRect = host.getBoundingClientRect();
  const bounds = onBody
    ? { left: 0, top: 0, right: window.innerWidth, bottom: readVisibleHeight() }
    : { left: hostRect.left, top: hostRect.top, right: hostRect.right, bottom: hostRect.bottom };
  if (bounds.bottom <= bounds.top) bounds.bottom = Number.POSITIVE_INFINITY;

  let placement: TooltipPosition["placement"] = "top";
  // `anchorTop` is the CSS top before the translate: -100% pulls the tip above the trigger.
  let anchorTop = trigger.top - gap;
  if (tipHeight > 0 && anchorTop - tipHeight < bounds.top + TOOLTIP_VIEWPORT_MARGIN) {
    placement = "bottom";
    anchorTop = trigger.bottom + gap;
    if (
      anchorTop + tipHeight > bounds.bottom - TOOLTIP_VIEWPORT_MARGIN &&
      trigger.top - gap >= bounds.top + TOOLTIP_VIEWPORT_MARGIN
    ) {
      placement = "top";
      anchorTop = trigger.top - gap;
    } else if (anchorTop + tipHeight > bounds.bottom - TOOLTIP_VIEWPORT_MARGIN) {
      anchorTop = Math.max(bounds.top + TOOLTIP_VIEWPORT_MARGIN, bounds.bottom - TOOLTIP_VIEWPORT_MARGIN - tipHeight);
    }
  }
  if (placement === "top" && tipHeight > 0 && anchorTop - tipHeight < bounds.top + TOOLTIP_VIEWPORT_MARGIN) {
    anchorTop = bounds.top + TOOLTIP_VIEWPORT_MARGIN + tipHeight;
  }

  const half = tipWidth / 2;
  const minLeft = bounds.left + TOOLTIP_VIEWPORT_MARGIN + half;
  const maxLeft = Math.max(minLeft, bounds.right - TOOLTIP_VIEWPORT_MARGIN - half);
  const viewportLeft = Math.min(Math.max(trigger.left + trigger.width / 2, minLeft), maxLeft);

  // Convert viewport coordinates to the coordinate space of the tooltip's real containing
  // block. The portal host is not always positioned (e.g. a static Dialog.Content inside a
  // fixed Overlay), so subtracting the host's rect would offset the tip by the dialog's
  // margin. Resolve the positioned ancestor the browser actually positions against; on
  // <body> the app's html/body never scrolls, so add the document scroll for standalone pages.
  const containing = containingBlock(tip);
  let left = viewportLeft;
  let top = anchorTop;
  if (containing === null) {
    left += window.scrollX;
    top += window.scrollY;
  } else {
    const blockRect = containing.getBoundingClientRect();
    // `left`/`top` are measured from the padding edge of the positioned ancestor, and an
    // absolute child scrolls with its own scrolling containing block.
    left = viewportLeft - blockRect.left - containing.clientLeft + containing.scrollLeft;
    top = anchorTop - blockRect.top - containing.clientTop + containing.scrollTop;
  }
  return { left, top, placement };
}
