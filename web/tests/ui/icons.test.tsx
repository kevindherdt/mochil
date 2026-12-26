// tests/ui/icons.test.tsx — the icon contract (card t_b591f7f3):
// one module maps meanings to glyphs, every glyph has one meaning, only the four
// allowed sizes exist, and every icon-only control carries an accessible name plus
// a tooltip on hover and keyboard focus that closes on Escape.
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Icon } from "../../src/ui/icons";
import { ICONS, ICON_NAMES, ICON_SIZES, ICON_STROKE_WIDTH } from "../../src/ui/icons";
import { IconButton } from "../../src/ui/IconButton";
import { Menu } from "../../src/ui/Menu";

afterEach(() => {
  cleanup();
  document.documentElement.style.removeProperty("--vvh");
  vi.restoreAllMocks();
});

const webSrc = join(process.cwd(), "src");

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) return sourceFiles(full);
    return /\.(ts|tsx)$/.test(entry) ? [full] : [];
  });
}

describe("icon module", () => {
  it("is the only file in src/ that imports the icon library directly", () => {
    const offenders = sourceFiles(webSrc)
      .filter((file) => !file.endsWith(join("ui", "icons.tsx")))
      .filter((file) => /from\s+["']lucide-react(?:\/[^"']*)?["']/.test(readFileSync(file, "utf8")));
    expect(offenders).toEqual([]);
  });

  it("maps each meaning to exactly one glyph and each glyph to exactly one meaning", () => {
    const glyphs = Object.values(ICONS);
    expect(new Set(glyphs).size).toBe(glyphs.length);
    expect(new Set(ICON_NAMES).size).toBe(ICON_NAMES.length);
    // A handful of meanings screens genuinely use must all be in the vocabulary.
    for (const meaning of [
      "play",
      "pause",
      "resume",
      "restart",
      "read",
      "download",
      "favourite",
      "watched",
      "search",
      "sort",
      "filter",
      "edit",
      "rename",
      "delete",
      "add",
      "close",
      "back",
      "refresh",
      "retry",
      "share",
      "settings",
      "more",
      "moveUp",
      "moveDown",
      "collections",
      "layout",
      "version",
      "audioTrack",
      "subtitles",
      "podcast",
      "voiceInput",
      "tools",
      "liveActivity",
      "retry",
      "reset",
    ]) {
      expect(ICON_NAMES).toContain(meaning);
    }
  });

  it("uses only 16 inline, 20 control, 24 primary and the dock's 22", () => {
    expect(ICON_SIZES).toEqual({ inline: 16, control: 20, primary: 24, dock: 22 });
    expect(ICON_STROKE_WIDTH).toBe(1.75);
    for (const [size, px] of Object.entries(ICON_SIZES)) {
      const { container } = render(<Icon name="play" size={size as keyof typeof ICON_SIZES} />);
      const svg = container.querySelector("svg")!;
      expect(svg.getAttribute("width")).toBe(String(px));
      expect(svg.getAttribute("height")).toBe(String(px));
      expect(svg.getAttribute("stroke-width")).toBe(String(ICON_STROKE_WIDTH));
      expect(svg.getAttribute("aria-hidden")).toBe("true");
      cleanup();
    }
  });
});

describe("IconButton accessible name and tooltip", () => {
  it("shows the tooltip on hover, on keyboard focus and closes it with Escape", () => {
    render(<IconButton icon="delete" label="Delete note" tooltip="Delete this note" />);
    const button = screen.getByRole("button", { name: "Delete note" });
    expect(screen.queryByRole("tooltip")).toBeNull();

    fireEvent.mouseEnter(button);
    expect(screen.getByRole("tooltip").textContent).toBe("Delete this note");
    expect(button.getAttribute("aria-describedby")).toBe(screen.getByRole("tooltip").id);
    fireEvent.mouseLeave(button);
    expect(screen.queryByRole("tooltip")).toBeNull();

    fireEvent.focus(button);
    expect(screen.getByRole("tooltip").textContent).toBe("Delete this note");
    fireEvent.keyDown(button, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.blur(button);
    fireEvent.mouseEnter(button);
    expect(screen.getByRole("tooltip")).toBeTruthy();
    button.focus();
    fireEvent.blur(button);
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("defaults the tooltip to the accessible name and never leaves it in the tab order", () => {
    render(<IconButton icon="play" label="Play" />);
    const button = screen.getByRole("button", { name: "Play" });
    fireEvent.mouseEnter(button);
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toBe("Play");
    expect(tip.getAttribute("tabindex")).toBeNull();
    expect(tip.getAttribute("aria-hidden")).toBeNull();
  });

  it("supports plain, filled, danger and round primary looks plus disabled and busy", () => {
    const onClick = vi.fn();
    const { container, rerender } = render(
      <>
        <IconButton icon="search" label="Search" />
        <IconButton icon="bookmark" label="Save" variant="filled" filled active pressed onClick={onClick} />
        <IconButton icon="delete" label="Delete" variant="danger" />
        <IconButton icon="play" label="Play" variant="primary" size="primary" progress={0.5} />
        <IconButton icon="download" label="Download" disabled />
        <IconButton icon="refresh" label="Refresh" busy />
      </>,
    );
    const buttons = screen.getAllByRole("button");
    expect(buttons).toHaveLength(6);
    expect(buttons[0]?.className).toMatch(/button/);
    expect(buttons[1]?.className).toMatch(/filled/);
    expect(buttons[1]?.className).toMatch(/active/);
    expect(buttons[1]?.getAttribute("aria-pressed")).toBe("true");
    expect(buttons[2]?.className).toMatch(/danger/);
    expect(buttons[3]?.className).toMatch(/primary/);
    expect(container.querySelector("svg[viewBox='0 0 46 46']")).toBeTruthy();
    expect((buttons[4] as HTMLButtonElement).disabled).toBe(true);
    expect((buttons[5] as HTMLButtonElement).disabled).toBe(true);
    expect(buttons[5]?.getAttribute("aria-busy")).toBe("true");

    fireEvent.click(buttons[1]!);
    expect(onClick).toHaveBeenCalledTimes(1);

    rerender(<IconButton icon="search" label="Search" onClick={onClick} />);
    fireEvent.click(screen.getByRole("button", { name: "Search" }));
    expect(onClick).toHaveBeenCalledTimes(2);
  });

  it("keeps every icon-only control on a 44px hit area and puts the tooltip outside pointer events", () => {
    const css = readFileSync(join(webSrc, "ui", "IconButton.module.css"), "utf8");
    expect(css).toMatch(/\.button\s*\{[^}]*width:\s*var\(--chrome-touch-min\)/s);
    expect(css).toMatch(/\.button\s*\{[^}]*height:\s*var\(--chrome-touch-min\)/s);
    expect(css).toMatch(/\.tooltip\s*\{[^}]*position:\s*absolute/s);
    expect(css).toMatch(/\.tooltip\s*\{[^}]*pointer-events:\s*none/s);
    expect(css).toMatch(/\.compact::before\s*\{[^}]*width:\s*var\(--chrome-touch-min\)[^}]*height:\s*var\(--chrome-touch-min\)/s);
  });

  it("ports the tooltip out of clipped ancestors so overflow-hidden cards and sheets cannot cut it", () => {
    const { container, unmount } = render(
      <div data-testid="clip" style={{ overflow: "hidden" }}>
        <IconButton icon="bookmark" label="Save bookmark" />
      </div>,
    );
    const clip = screen.getByTestId("clip");
    fireEvent.mouseEnter(screen.getByRole("button", { name: "Save bookmark" }));
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toBe("Save bookmark");
    expect(clip.contains(tip)).toBe(false);
    expect(container.contains(tip)).toBe(false);
    expect(document.body.contains(tip)).toBe(true);
    unmount();

    render(
      <div role="dialog" data-testid="dialog">
        <div data-testid="sheet-clip" style={{ overflowY: "auto" }}>
          <IconButton icon="close" label="Close" />
        </div>
      </div>,
    );
    const dialog = screen.getByTestId("dialog");
    const sheetClip = screen.getByTestId("sheet-clip");
    fireEvent.mouseEnter(screen.getByRole("button", { name: "Close" }));
    const dialogTip = screen.getByRole("tooltip");
    expect(sheetClip.contains(dialogTip)).toBe(false);
    expect(dialog.contains(dialogTip)).toBe(true);
  });

  it("flips the tooltip below a control near the top edge and keeps it inside the viewport", () => {
    document.documentElement.style.setProperty("--vvh", "768px");
    const rect = (top: number, left: number, width: number, height: number): DOMRect =>
      ({
        top,
        left,
        width,
        height,
        bottom: top + height,
        right: left + width,
        x: left,
        y: top,
        toJSON: () => ({}),
      }) as DOMRect;
    render(<IconButton icon="bookmark" label="Save bookmark" />);
    const button = screen.getByRole("button", { name: "Save bookmark" });
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      if (this.getAttribute("role") === "tooltip") return rect(0, 0, 120, 30);
      return rect(2, 100, 24, 24);
    });
    fireEvent.mouseEnter(button);
    const low = screen.getByRole("tooltip");
    // No room above: it opens below the trigger instead of past the top edge.
    expect(low.style.top).toBe("34px");
    expect(low.style.transform).toBe("translate(-50%)");
    expect(low.style.left).toBe("112px");

    fireEvent.mouseLeave(button);
    (HTMLElement.prototype.getBoundingClientRect as unknown as { mockRestore: () => void }).mockRestore();
    const nearRight = rect(300, 1010, 24, 24);
    const tipRect = rect(0, 0, 120, 30);
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      return this.getAttribute("role") === "tooltip" ? tipRect : nearRight;
    });
    fireEvent.mouseEnter(button);
    const high = screen.getByRole("tooltip");
    // Opens above and slides left enough to stay 8px inside the right edge (1024 - 8 - 60).
    expect(high.style.top).toBe("292px");
    expect(high.style.transform).toBe("translate(-50%, -100%)");
    expect(high.style.left).toBe("956px");
  });

  it("positions a tooltip against its real containing block inside a static dialog", () => {
    document.documentElement.style.setProperty("--vvh", "768px");
    const rect = (top: number, left: number, width: number, height: number): DOMRect =>
      ({
        top,
        left,
        width,
        height,
        bottom: top + height,
        right: left + width,
        x: left,
        y: top,
        toJSON: () => ({}),
      }) as DOMRect;
    render(
      <div data-testid="overlay" style={{ position: "fixed" }}>
        <div role="dialog" data-testid="static-dialog" style={{ width: 680 }}>
          <IconButton icon="search" label="Search" />
        </div>
      </div>,
    );
    const overlayRect = rect(20, 10, 1024, 768);
    const dialogRect = rect(60, 170, 680, 500);
    const triggerRect = rect(130, 220, 44, 44);
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      if (this.getAttribute("role") === "tooltip") return rect(0, 0, 120, 30);
      if (this.dataset.testid === "overlay") return overlayRect;
      if (this.dataset.testid === "static-dialog") return dialogRect;
      if (this.tagName === "BUTTON") return triggerRect;
      return rect(0, 0, 0, 0);
    });
    fireEvent.mouseEnter(screen.getByRole("button", { name: "Search" }));
    const tip = screen.getByRole("tooltip");
    expect(screen.getByTestId("static-dialog").contains(tip)).toBe(true);
    // The static dialog is not the tooltip's containing block; the fixed overlay is. The
    // tip is placed at the trigger's centre relative to the overlay, not the dialog host.
    // Trigger centre x = 220 + 22 = 242 -> 242 - 10 = 232; anchor top = 130 - 8 = 122 -> 102.
    expect(tip.style.left).toBe("232px");
    expect(tip.style.top).toBe("102px");
    expect(tip.style.transform).toBe("translate(-50%, -100%)");
  });

  it("forwards disclosure expanded/controls and does not announce pressed on a disclosure", () => {
    render(
      <>
        <IconButton icon="tools" label="Tools" active expanded={false} controls="tools-panel" />
        <IconButton icon="play" label="Play" active />
      </>,
    );
    const tools = screen.getByRole("button", { name: "Tools" });
    expect(tools.getAttribute("aria-expanded")).toBe("false");
    expect(tools.getAttribute("aria-controls")).toBe("tools-panel");
    expect(tools.getAttribute("aria-pressed")).toBeNull();
    expect(screen.getByRole("button", { name: "Play" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("gives every IconButton in src/ an explicit label, and Menu its own tooltip", () => {
    const offenders: string[] = [];
    for (const file of sourceFiles(webSrc)) {
      const text = readFileSync(file, "utf8");
      const starts = [...text.matchAll(/<IconButton\b/g)].map((match) => match.index ?? 0);
      for (const start of starts) {
        const end = text.indexOf("/>", start);
        const block = text.slice(start, end === -1 ? start + 400 : end);
        if (!/\blabel=/.test(block)) offenders.push(file);
      }
    }
    expect(offenders).toEqual([]);

    render(<Menu label="Shelves" icon="layout" items={[{ id: "a", label: "A" }]} onSelect={() => {}} />);
    const trigger = screen.getByRole("button", { name: "Shelves" });
    fireEvent.mouseEnter(trigger);
    expect(screen.getByRole("tooltip").textContent).toBe("Shelves");
    fireEvent.keyDown(trigger, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.focus(trigger);
    expect(screen.getByRole("tooltip").textContent).toBe("Shelves");
  });
});
