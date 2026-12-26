import { useState } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { FilterChips, FilterChipsSkeleton } from "../../src/ui/FilterChips";

const items = [
  { id: "all", label: "All", count: 12 },
  { id: "in_progress", label: "In Progress", count: 3 },
  { id: "unread", label: "Unread", count: 9 },
];

function Harness({ onSelect }: { onSelect?: (id: string) => void }) {
  const [active, setActive] = useState("all");
  return (
    <FilterChips
      label="Status filter"
      items={items}
      activeId={active}
      onSelect={(id) => {
        onSelect?.(id);
        setActive(id);
      }}
    />
  );
}

afterEach(cleanup);

describe("FilterChips text tabs", () => {
  it("is a labelled tablist with quiet counts and one roving tab stop", () => {
    render(<Harness />);
    const tablist = screen.getByRole("tablist", { name: "Status filter" });
    expect(tablist.getAttribute("aria-label")).toBe("Status filter");
    const all = screen.getByRole("tab", { name: /All/ });
    const progress = screen.getByRole("tab", { name: /In Progress/ });

    expect(all.getAttribute("aria-selected")).toBe("true");
    expect(progress.getAttribute("aria-selected")).toBe("false");
    expect(all.getAttribute("tabindex")).toBe("0");
    expect(progress.getAttribute("tabindex")).toBe("-1");
    expect(all.querySelector("span")?.textContent).toBe("12");
    expect(progress.querySelector("span")?.textContent).toBe("3");
  });

  it("selects on click and moves the tab stop", () => {
    const onSelect = vi.fn();
    render(<Harness onSelect={onSelect} />);
    const all = screen.getByRole("tab", { name: /All/ });
    const unread = screen.getByRole("tab", { name: /Unread/ });

    fireEvent.click(unread);

    expect(onSelect).toHaveBeenCalledWith("unread");
    expect(unread.getAttribute("aria-selected")).toBe("true");
    expect(all.getAttribute("aria-selected")).toBe("false");
    expect(unread.getAttribute("tabindex")).toBe("0");
    expect(all.getAttribute("tabindex")).toBe("-1");
  });

  it("moves and selects with arrow keys, wrapping, and Home/End, moving focus with it", () => {
    const onSelect = vi.fn();
    render(<Harness onSelect={onSelect} />);
    const all = screen.getByRole("tab", { name: /All/ });
    const progress = screen.getByRole("tab", { name: /In Progress/ });
    const unread = screen.getByRole("tab", { name: /Unread/ });

    all.focus();
    fireEvent.keyDown(all, { key: "ArrowRight" });
    expect(onSelect).toHaveBeenLastCalledWith("in_progress");
    expect(progress.getAttribute("aria-selected")).toBe("true");
    expect(document.activeElement).toBe(progress);

    fireEvent.keyDown(progress, { key: "ArrowRight" });
    expect(onSelect).toHaveBeenLastCalledWith("unread");
    expect(document.activeElement).toBe(unread);

    fireEvent.keyDown(unread, { key: "ArrowRight" });
    expect(onSelect).toHaveBeenLastCalledWith("all");
    expect(document.activeElement).toBe(all);

    fireEvent.keyDown(all, { key: "ArrowLeft" });
    expect(onSelect).toHaveBeenLastCalledWith("unread");
    expect(document.activeElement).toBe(unread);

    fireEvent.keyDown(unread, { key: "Home" });
    expect(onSelect).toHaveBeenLastCalledWith("all");
    expect(document.activeElement).toBe(all);

    fireEvent.keyDown(all, { key: "End" });
    expect(onSelect).toHaveBeenLastCalledWith("unread");
    expect(document.activeElement).toBe(unread);
  });

  it("reserves the tab-row height while loading", () => {
    const { container } = render(<FilterChipsSkeleton />);
    const row = container.querySelector("[data-filter-chips-loading]");
    expect(row).not.toBeNull();
    expect(row?.getAttribute("aria-hidden")).toBe("true");
    expect(row?.children).toHaveLength(3);
    const css = readFileSync(join(process.cwd(), "src/ui/FilterChips.module.css"), "utf8");
    expect(css).toMatch(/\.chipSkeleton\s*\{[^}]*min-height:\s*var\(--chrome-touch-min\)/s);
  });

  it("draws underlined text tabs with quiet counts, not pills or segments", () => {
    const css = readFileSync(join(process.cwd(), "src/ui/FilterChips.module.css"), "utf8");
    expect(css).toMatch(/\.chip\s*\{[^}]*border-bottom:\s*var\(--chrome-ring\)\s+solid\s+transparent/s);
    expect(css).toMatch(/\.active[\s\S]*border-bottom-color:\s*var\(--color-accent\)/);
    expect(css).toMatch(/\.chip\s*\{[^}]*min-height:\s*var\(--chrome-touch-min\)/s);
    expect(css).not.toMatch(/border-radius:\s*var\(--radius-pill\)/);
  });

  it("keeps the focus ring unclipped inside the chip and the hairline flush under the tabs", () => {
    const css = readFileSync(join(process.cwd(), "src/ui/FilterChips.module.css"), "utf8");
    const row = css.match(/\.row\s*\{([^}]*)\}/s)?.[1] ?? "";
    const chip = css.match(/\.chip\s*\{([^}]*)\}/s)?.[1] ?? "";
    const focus = css.match(/\.chip:focus-visible\s*\{([^}]*)\}/s)?.[1] ?? "";

    // The row is a horizontal scroll container, so it clips in both axes. It must NOT carry block padding or a
    // negative margin: block padding would push the row's hairline border-bottom 4px below the 44px tabs and
    // detach the active accent underline from the divider (or paint the divider over main's top edge).
    expect(row).toMatch(/overflow-x:\s*auto/);
    expect(row).toMatch(/border-bottom:\s*var\(--chrome-hairline\)\s+solid\s+var\(--color-divider\)/);
    expect(row).not.toMatch(/padding-block/);
    expect(row).not.toMatch(/margin-block/);
    expect(row).not.toMatch(/padding:\s*var\(/);

    // The ring is drawn inset inside the chip's own 44px border box, where the scroll container cannot clip it
    // and the chip's accent underline (2px border-bottom at the bottom of that same box) stays on the hairline.
    expect(chip).toMatch(/min-height:\s*var\(--chrome-touch-min\)/);
    expect(chip).toMatch(/padding:\s*0\s+var\(--space-/);
    // The inline chip padding is ring room, not an indent: the row pulls the same amount back out so the first
    // tab label stays flush with the content column.
    const padToken = chip.match(/padding:\s*0\s+var\((--space-\d+)\)/)?.[1];
    expect(padToken).toBeDefined();
    expect(row).toContain(`margin-inline: calc(var(${padToken}) * -1)`);
    expect(focus).toMatch(/outline:\s*var\(--chrome-ring\)\s+solid\s+var\(--color-accent\)/);
    expect(focus).toMatch(/outline-offset:\s*var\(--chrome-ring-offset-inset\)/);
    expect(focus).not.toMatch(/outline-offset:\s*var\(--chrome-ring-offset\)\s*;/);
  });
});
