// tests/ui/context-menu.test.tsx — a long ContextMenu action list is capped and scrolls inside the visible
// viewport like ui/Menu, and scrolling that capped panel must not be mistaken for a page scroll that closes it.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContextMenu, type ContextMenuItem, type ContextMenuRequest } from "../../src/ui/ContextMenu";
import styles from "../../src/ui/ContextMenu.module.css";

const visible = 844;

function rect(box: { top: number; bottom: number; left: number; right: number; width: number; height: number }): DOMRect {
  return { ...box, x: box.left, y: box.top, toJSON: () => box } as DOMRect;
}

function items(count: number): ContextMenuItem[] {
  return Array.from({ length: count }, (_, index) => ({ id: `action-${index}`, label: `Action ${index}` }));
}

function stubGeometry(panelHeight: number) {
  return vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    if (this.getAttribute("role") === "menu") {
      return rect({ top: 0, bottom: panelHeight, left: 0, right: 224, width: 224, height: panelHeight });
    }
    return rect({ top: 0, bottom: 800, left: 0, right: 400, width: 400, height: 800 });
  });
}

function openMenu(request: ContextMenuRequest, panelHeight: number) {
  stubGeometry(panelHeight);
  const container = createRef<HTMLDivElement>();
  const onClose = vi.fn();
  render(
    <div ref={container}>
      <ContextMenu container={container} request={request} onSelect={() => {}} onClose={onClose} />
    </div>,
  );
  return { panel: screen.getByRole("menu"), onClose };
}

afterEach(() => {
  cleanup();
  document.documentElement.style.removeProperty("--vvh");
  vi.restoreAllMocks();
});

describe("ContextMenu viewport bound", () => {
  it("caps a long list and keeps the menu open when its own panel scrolls", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const { panel, onClose } = openMenu({ x: 20, y: 100, items: items(40) }, 40 * 44);
    // cap = visible - 16 = 828
    expect(panel.style.maxHeight).toBe("828px");
    expect(panel.className).toContain(styles.scrollable);

    fireEvent.scroll(panel);
    expect(onClose).not.toHaveBeenCalled();

    // A scroll anywhere else still closes it, since the panel is pinned to viewport coordinates.
    fireEvent.scroll(document.body);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("leaves a short action list uncapped and still closes on page scroll and resize", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const { panel, onClose } = openMenu({ x: 20, y: 100, items: items(3) }, 3 * 44);
    expect(panel.style.maxHeight).toBe("");
    expect(panel.className).not.toContain(styles.scrollable);

    fireEvent.scroll(window);
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent(window, new Event("resize"));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
