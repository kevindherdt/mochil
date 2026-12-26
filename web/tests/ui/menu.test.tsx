// tests/ui/menu.test.tsx — the library shelf picker can list dozens of libraries, and an unbounded popover ran the
// tail off the bottom of a phone screen with no way to scroll to it. Menu now measures the trigger per open, picks
// the side with more visible room, caps and scrolls only when the list actually overflows, and brings the checked
// item into view. A short menu must stay exactly as it was: below the trigger, natural height, no scroll class.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Menu, type MenuItem } from "../../src/ui/Menu";
import styles from "../../src/ui/Menu.module.css";

const visible = 844;
const trigger = { top: 16, bottom: 48, left: 8, right: 40, width: 32, height: 32 } as DOMRect;
const triggerNearBottom = { top: 770, bottom: 802, left: 8, right: 40, width: 32, height: 32 } as DOMRect;

function rect(box: { top: number; bottom: number; left: number; right: number; width: number; height: number }): DOMRect {
  return { ...box, x: box.left, y: box.top, toJSON: () => box } as DOMRect;
}

function manyItems(count: number): MenuItem[] {
  return Array.from({ length: count }, (_, index) => ({ id: `lib-${index}`, label: `Library ${index}` }));
}

/** Stub the trigger (wrap span) and the panel's natural height in jsdom, which has no layout engine. */
function stubGeometry(triggerBox: DOMRect, panelHeight: number) {
  return vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    if (this.getAttribute("role") === "menu") {
      return rect({ top: 0, bottom: panelHeight, left: 0, right: 200, width: 200, height: panelHeight });
    }
    return rect(triggerBox);
  });
}

function openMenu(triggerBox: DOMRect, panelHeight: number) {
  stubGeometry(triggerBox, panelHeight);
  const onSelect = vi.fn();
  render(
    <Menu
      items={manyItems(40)}
      activeIds={["lib-0"]}
      onSelect={onSelect}
      icon="layout"
      label="Shelves"
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Shelves" }));
  return { panel: screen.getByRole("menu"), onSelect };
}

afterEach(() => {
  cleanup();
  document.documentElement.style.removeProperty("--vvh");
  delete (Element.prototype as { scrollIntoView?: unknown }).scrollIntoView;
  vi.restoreAllMocks();
});

describe("Menu viewport bound", () => {
  it("bounds a long list to the room below the trigger and makes it scroll", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const { panel } = openMenu(trigger, 40 * 44);
    // room = 844 - 48 (trigger bottom) - 4 (gap) - 8 (margin) = 784
    expect(panel.style.maxHeight).toBe("784px");
    expect(panel.className).toContain(styles.scrollable);
    expect(panel.className).not.toContain(styles.panelAbove);
  });

  it("opens upward with the space above when the trigger sits near the bottom", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const { panel } = openMenu(triggerNearBottom, 40 * 44);
    // room above = 770 - 4 - 8 = 758, below only 34
    expect(panel.className).toContain(styles.panelAbove);
    expect(panel.style.maxHeight).toBe("758px");
    expect(panel.className).toContain(styles.scrollable);
  });

  it("leaves a short list unchanged below the trigger with no cap or scroll class", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    stubGeometry(trigger, 3 * 44);
    render(<Menu items={manyItems(3)} onSelect={() => {}} icon="layout" label="Shelves" />);
    fireEvent.click(screen.getByRole("button", { name: "Shelves" }));
    const panel = screen.getByRole("menu");
    expect(panel.style.maxHeight).toBe("");
    expect(panel.className).not.toContain(styles.scrollable);
    expect(panel.className).not.toContain(styles.panelAbove);
  });

  it("recomputes the bound when the viewport resizes while open", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const { panel } = openMenu(trigger, 40 * 44);
    expect(panel.style.maxHeight).toBe("784px");
    document.documentElement.style.setProperty("--vvh", "600px");
    fireEvent(window, new Event("resize"));
    // room = 600 - 48 - 4 - 8 = 540
    expect(panel.style.maxHeight).toBe("540px");
  });

  it("brings the checked item into view when the panel opens", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const scrollIntoView = vi.fn();
    Object.defineProperty(Element.prototype, "scrollIntoView", {
      configurable: true,
      writable: true,
      value: scrollIntoView,
    });
    openMenu(trigger, 40 * 44);
    const checked = screen.getAllByRole("menuitemradio").find((item) => item.getAttribute("aria-checked") === "true");
    expect(checked).toBeDefined();
    expect(scrollIntoView).toHaveBeenCalledWith({ block: "nearest" });
    expect(scrollIntoView.mock.instances[0]).toBe(checked);
  });

  it("keeps the menu roles, checked state and close behaviours", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const onSelect = vi.fn();
    render(<Menu items={manyItems(3)} activeIds={["lib-1"]} onSelect={onSelect} icon="layout" label="Shelves" />);
    const triggerButton = screen.getByRole("button", { name: "Shelves" });
    expect(triggerButton.getAttribute("aria-haspopup")).toBe("menu");
    expect(triggerButton.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(triggerButton);
    expect(triggerButton.getAttribute("aria-expanded")).toBe("true");
    const menu = screen.getByRole("menu");
    expect(triggerButton.getAttribute("aria-controls")).toBe(menu.id);
    const radios = screen.getAllByRole("menuitemradio");
    expect(radios).toHaveLength(3);
    expect(radios[1]?.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(radios[2]!);
    expect(onSelect).toHaveBeenCalledWith("lib-2");
    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.click(triggerButton);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.click(triggerButton);
    fireEvent.mouseDown(document.body);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("returns focus to the trigger after a choice and after Escape, but not when focus moved elsewhere", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    stubGeometry(trigger, 3 * 44);
    const onSelect = vi.fn();
    render(
      <Menu
        items={manyItems(3)}
        onSelect={onSelect}
        icon="layout"
        label="Shelves"
      />,
    );
    const triggerButton = screen.getByRole("button", { name: "Shelves" });
    triggerButton.focus();
    fireEvent.click(triggerButton);
    const first = screen.getAllByRole("menuitemradio")[1]!;
    first.focus();
    fireEvent.click(first);
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(triggerButton);

    fireEvent.click(triggerButton);
    const second = screen.getAllByRole("menuitemradio")[0]!;
    second.focus();
    fireEvent.keyDown(second, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(triggerButton);

    fireEvent.click(triggerButton);
    const elsewhere = document.createElement("button");
    elsewhere.textContent = "Elsewhere";
    document.body.appendChild(elsewhere);
    elsewhere.focus();
    fireEvent.keyDown(elsewhere, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(elsewhere);
    elsewhere.remove();
  });

  it("reports menu and tooltip open and close to an owner that opts in", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    stubGeometry(trigger, 3 * 44);
    const onOpenChange = vi.fn();
    const onTooltipOpenChange = vi.fn();
    const { unmount } = render(
      <Menu
        items={manyItems(3)}
        onSelect={() => {}}
        icon="layout"
        label="Shelves"
        onOpenChange={onOpenChange}
        onTooltipOpenChange={onTooltipOpenChange}
      />,
    );
    const triggerButton = screen.getByRole("button", { name: "Shelves" });

    fireEvent.mouseEnter(triggerButton);
    expect(onTooltipOpenChange.mock.calls).toEqual([[true]]);
    fireEvent.mouseLeave(triggerButton);
    expect(onTooltipOpenChange.mock.calls).toEqual([[true], [false]]);

    fireEvent.click(triggerButton);
    expect(onOpenChange.mock.calls).toEqual([[true]]);
    fireEvent.click(triggerButton);
    expect(onOpenChange.mock.calls).toEqual([[true], [false]]);

    fireEvent.click(triggerButton);
    unmount();
    expect(onOpenChange.mock.calls).toEqual([[true], [false], [true], [false]]);
  });

  it("ports its tooltip out of clipping ancestors and flips it below a trigger at the top edge", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const tipBox = rect({ top: 0, bottom: 25, left: 0, right: 120, width: 120, height: 25 });
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      if (this.getAttribute("role") === "tooltip") return tipBox;
      return rect(trigger);
    });
    const { container } = render(
      <div style={{ overflow: "hidden" }}>
        <Menu items={manyItems(3)} onSelect={() => {}} icon="sort" label="Sort and view" />
      </div>,
    );
    const triggerButton = screen.getByRole("button", { name: "Sort and view" });
    fireEvent.mouseEnter(triggerButton);
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toBe("Sort and view");
    expect(container.contains(tip)).toBe(false);
    expect(document.body.contains(tip)).toBe(true);
    expect(triggerButton.getAttribute("aria-describedby")).toBe(tip.id);
    // Trigger top is 16px: a 25px tooltip does not fit above (16 - 4 - 25 < 8), so it opens
    // below the trigger (48 + 4 = 52px) instead of being clipped by the shell's top edge.
    expect(tip.style.top).toBe("52px");
    expect(tip.style.transform).toBe("translate(-50%)");
    expect(tip.style.visibility).toBe("");

    fireEvent.keyDown(triggerButton, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).toBeNull();
    expect(triggerButton.getAttribute("aria-describedby")).toBeNull();
  });

  it("keeps a tooltip with room above the trigger above it", () => {
    document.documentElement.style.setProperty("--vvh", `${visible}px`);
    const midTrigger = { top: 400, bottom: 432, left: 500, right: 532, width: 32, height: 32 } as DOMRect;
    const tipBox = rect({ top: 0, bottom: 25, left: 0, right: 120, width: 120, height: 25 });
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      if (this.getAttribute("role") === "tooltip") return tipBox;
      return rect(midTrigger);
    });
    render(<Menu items={manyItems(3)} onSelect={() => {}} icon="sort" label="Sort and view" />);
    fireEvent.focus(screen.getByRole("button", { name: "Sort and view" }));
    const tip = screen.getByRole("tooltip");
    // Trigger top 400: anchor at 400 - 4 = 396px, translated up by 100%.
    expect(tip.style.top).toBe("396px");
    expect(tip.style.transform).toBe("translate(-50%, -100%)");
  });

  it("keeps the stylesheet on tokens with no vh/dvh units", () => {
    const css = readFileSync(join(process.cwd(), "src/ui/Menu.module.css"), "utf8");
    expect(css).not.toMatch(/\d\s*(?:[sdl]?vh|dvh|lvh|svh)\b/i);
    expect(css).toMatch(/\.panelAbove\s*\{[^}]*bottom:\s*calc\(100%\s*\+\s*var\(--space-4\)\)/);
    expect(css).toMatch(/\.scrollable\s*\{[^}]*overflow-y:\s*auto[^}]*overscroll-behavior:\s*contain/);
  });

  it("uses theme ink for the open option value so light themes stay readable", () => {
    const css = readFileSync(join(process.cwd(), "src/ui/Menu.module.css"), "utf8");
    expect(css).toMatch(
      /\.trigger\[aria-expanded="true"\]\s+\.value\s*\{[^}]*color:\s*var\(--color-text\)/,
    );
  });

  it("follows the icon-button colour variables in the detail hero and stays muted elsewhere", () => {
    const css = readFileSync(join(process.cwd(), "src/ui/Menu.module.css"), "utf8");
    expect(css).toMatch(
      /\.trigger\s*\{[^}]*color:\s*var\(--menu-trigger-color,\s*var\(--color-muted\)\)/s,
    );
    expect(css).toMatch(
      /\.trigger:hover\s*\{[^}]*background:\s*var\(--menu-trigger-hover,\s*var\(--color-raised\)\)[^}]*color:\s*var\(--menu-trigger-hover-color,\s*var\(--color-text\)\)/s,
    );
    expect(css).toMatch(
      /\.trigger:focus-visible\s*\{[^}]*outline:\s*var\(--chrome-ring\)\s+solid\s+var\(--color-accent\)[^}]*outline-offset:\s*var\(--chrome-ring-offset\)/s,
    );
    const iconCss = readFileSync(join(process.cwd(), "src/ui/IconButton.module.css"), "utf8");
    expect(iconCss).toMatch(
      /\.button:focus-visible\s*\{[^}]*outline:\s*var\(--chrome-ring\)\s+solid\s+var\(--color-accent\)[^}]*outline-offset:\s*var\(--chrome-ring-offset\)/s,
    );
  });
});
