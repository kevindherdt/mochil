import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BookCard } from "../../src/ui/BookCard";
import { CoverImage } from "../../src/ui/CoverImage";
import { GroupCard } from "../../src/ui/GroupCard";
import { MusicCard } from "../../src/ui/MusicCard";
import { VideoCard } from "../../src/ui/VideoCard";

afterEach(cleanup);

const here = dirname(fileURLToPath(import.meta.url));
const ui = join(here, "..", "..", "src", "ui");
const webSrc = join(here, "..", "..", "src");
const mediaCardCss = readFileSync(join(ui, "MediaCard.module.css"), "utf8");
const coverCss = readFileSync(join(ui, "CoverImage.module.css"), "utf8");
const tokensCss = readFileSync(join(webSrc, "styles", "tokens.css"), "utf8");

/** The declaration body of a top-level rule, by exact selector. */
function rule(css: string, selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = css.match(new RegExp(`${escaped}\\s*\\{([^}]*)\\}`));
  if (!match) throw new Error(`missing rule ${selector}`);
  return match[1] ?? "";
}

describe("media card shell (24 Dec 2026 redesign)", () => {
  it("removes the box: no border, fill, padding or box shadow on the card", () => {
    const card = rule(mediaCardCss, ".card");
    expect(card).toMatch(/background:\s*none/);
    expect(card).toMatch(/border:\s*none/);
    expect(card).toMatch(/padding:\s*0/);
    expect(card).toMatch(/box-shadow:\s*none/);
    expect(card).not.toMatch(/border-color/);
  });

  it("makes the artwork the card: radius 12, soft shadow, and hover scales only the artwork on hover devices", () => {
    const art = rule(mediaCardCss, ".art");
    expect(art).toMatch(/border-radius:\s*var\(--radius-12\)/);
    expect(art).toMatch(/box-shadow:\s*var\(--shadow-/);
    expect(art).toMatch(/transition:\s*transform/);
    expect(rule(mediaCardCss, ".card.hoverable:hover .art")).toMatch(/transform:\s*scale\(var\(--hover-scale\)\)/);
    expect(mediaCardCss).not.toMatch(/\.card:hover\s*\{[^}]*transform/);
    expect(mediaCardCss).not.toMatch(/\.card:hover\s+\.art/);
    // The focus ring stays available on every device, including touch/keyboard.
    expect(rule(mediaCardCss, ".card:focus-visible")).toMatch(/outline:\s*var\(--chrome-ring\)\s+solid\s+var\(--color-accent\)/);
  });

  it("sets the title in the UI face at 15/600 on one line and the second line at 13 muted", () => {
    const title = rule(mediaCardCss, ".title");
    expect(title).toMatch(/font-family:\s*var\(--font-ui\)/);
    expect(title).toMatch(/font-size:\s*var\(--font-size-15\)/);
    expect(title).toMatch(/font-weight:\s*600/);
    expect(title).toMatch(/white-space:\s*nowrap/);
    const subtitle = rule(mediaCardCss, ".subtitle");
    expect(subtitle).toMatch(/color:\s*var\(--color-muted\)/);
    expect(subtitle).toMatch(/font-size:\s*var\(--font-size-13\)/);
  });

  it("marks the card hoverable only when the device has a fine hover pointer", () => {
    const original = window.matchMedia;
    try {
      Object.defineProperty(window, "matchMedia", {
        configurable: true,
        writable: true,
        value: vi.fn((query: string) => ({
          matches: false,
          media: query,
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        })),
      });
      const { container, rerender } = render(<BookCard title="Touch" author="A" coverUrl="" />);
      expect(container.querySelector('[role="button"]')?.className).not.toMatch(/hoverable/);

      Object.defineProperty(window, "matchMedia", {
        configurable: true,
        writable: true,
        value: vi.fn((query: string) => ({
          matches: true,
          media: query,
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        })),
      });
      rerender(<BookCard title="Touch" author="A" coverUrl="" />);
      expect(container.querySelector('[role="button"]')?.className).toMatch(/hoverable/);
    } finally {
      Object.defineProperty(window, "matchMedia", { configurable: true, writable: true, value: original });
    }
  });

  it("rides the generated motion tokens so e-ink and reduced motion stay still", () => {
    expect(tokensCss).toMatch(/--hover-scale:1\.025/);
    expect(tokensCss).toMatch(/:root\[data-palette="eink"\]\{[^}]*--hover-scale:1[};]/);
    expect(tokensCss).toMatch(/@media \(prefers-reduced-motion:reduce\)\{:root\{[^}]*--hover-scale:1[};]/);
  });
});

describe("whole artwork option", () => {
  it("shows the full cover centered over a blurred, darkened copy of the same image", () => {
    const whole = rule(coverCss, ".whole");
    expect(whole).toMatch(/background:\s*var\(--color-surface\)/);
    const imageWhole = rule(coverCss, ".whole .imageWhole");
    expect(imageWhole).toMatch(/object-fit:\s*contain/);
    expect(imageWhole).toMatch(/object-position:\s*center/);
    const backdrop = rule(coverCss, ".backdropImage");
    expect(backdrop).toMatch(/filter:\s*blur\(/);
    expect(backdrop).toMatch(/transform:\s*scale\(/);
    expect(rule(coverCss, ".backdrop::after")).toMatch(/background:\s*rgb\(var\(--elev-rgb\) \/ 55%\)/);

    const { container } = render(
      <CoverImage src="/square-cover.jpg" alt="" ratio="16x9" whole />,
    );
    const root = container.querySelector("[data-artwork-whole]");
    expect(root).not.toBeNull();
    const image = container.querySelector("img[data-artwork-image]");
    expect(image?.getAttribute("src")).toBe("/square-cover.jpg");
    expect(image?.className).toMatch(/imageWhole/);
    // The backdrop is drawn from the same image once it loads; the main image is the visible cover.
    expect(container.querySelector("[data-artwork-backdrop]")).toBeNull();
    fireEvent.load(image!);
    expect(container.querySelector("img[data-artwork-backdrop]")?.getAttribute("src")).toBe("/square-cover.jpg");
  });

  it("drops the backdrop and blur in e-ink, leaving a plain theme surface", () => {
    expect(coverCss).toMatch(/:root\[data-palette="eink"\] \.whole\s*\{[^}]*background:\s*var\(--color-surface\)/);
    expect(coverCss).toMatch(/:root\[data-palette="eink"\] \.backdrop\s*\{[^}]*display:\s*none/);
    expect(coverCss).toMatch(/:root\[data-palette="eink"\] \.backdropImage\s*\{[^}]*filter:\s*none/);
  });
});

describe("artwork overlays", () => {
  it("draws progress as a slim bar flush with the bottom edge, with no gradient or backdrop filter", () => {
    const track = rule(coverCss, ".progressTrack");
    expect(track).toMatch(/left:\s*0/);
    expect(track).toMatch(/right:\s*0/);
    expect(track).toMatch(/bottom:\s*0/);
    expect(track).toMatch(/height:\s*var\(--space-4\)/);
    const declarations = coverCss.replace(/\/\*[\s\S]*?\*\//g, "");
    expect(declarations).not.toMatch(/gradient|backdrop-filter/i);
  });

  it("keeps progress, finished, volume, format label and now-playing states on the card", () => {
    const toggle = vi.fn();
    const click = vi.fn();
    const { container } = render(
      <BookCard
        title="Dune"
        author="Frank Herbert"
        coverUrl=""
        kindIcon="book"
        seriesIndex={3}
        progress={0.42}
        formatLabel="4K HDR"
        nowPlaying={{ isPlaying: false, onTogglePlay: toggle }}
        onClick={click}
      />,
    );
    expect(container.querySelector("[data-kind-glyph]")).not.toBeNull();
    expect(screen.getByText("Vol. 3")).toBeTruthy();
    expect(screen.getByText("4K HDR")).toBeTruthy();
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe("42");
    expect(bar.querySelector("div")?.style.width).toBe("42%");
    const play = screen.getByRole("button", { name: "Play Dune" });
    fireEvent.click(play);
    expect(toggle).toHaveBeenCalledTimes(1);
    expect(click).not.toHaveBeenCalled();
  });

  it("shows the finished check instead of a progress bar", () => {
    render(<BookCard title="Done" author="Author" coverUrl="" finished progress={1} />);
    expect(screen.getByLabelText("Finished")).toBeTruthy();
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("omits the kind glyph when the shelf is one kind (no kindIcon passed)", () => {
    const { container } = render(<BookCard title="Plain" author="Author" coverUrl="" />);
    expect(container.querySelector("[data-kind-glyph]")).toBeNull();
  });

  it("keeps white-text chips at the 82% AA step and the bookmark touch target inside the artwork", () => {
    for (const selector of [".topRight button", ".kindIcon", ".badge", ".formatLabel"]) {
      expect(rule(coverCss, selector)).toMatch(/background:\s*rgb\(var\(--elev-rgb\) \/ 82%\)/);
    }
    const slot = rule(coverCss, ".topRight");
    expect(slot).toMatch(/top:\s*var\(--space-12\)/);
    expect(slot).toMatch(/right:\s*var\(--space-12\)/);
    // Hover uses the themed accent/accent-ink pair rather than recolouring the glyph on the translucent chip.
    const hover = rule(coverCss, ".topRight button:hover");
    expect(hover).toMatch(/background:\s*var\(--color-accent\)/);
    expect(hover).toMatch(/color:\s*var\(--color-accent-ink\)/);
  });
});

describe("titled artwork fallback", () => {
  it("gives every media card family a themed fallback carrying its title when artwork is missing", () => {
    const { container } = render(
      <>
        <BookCard title="Book Fallback" author="A" coverUrl="" />
        <VideoCard title="Video Fallback" meta="Movie" coverUrl="" />
        <MusicCard title="Music Fallback" artist="B" coverUrl="" />
        <GroupCard name="Group Fallback" count={2} coverUrl="" />
      </>,
    );
    const fallbacks = [...container.querySelectorAll("[data-artwork-fallback]")];
    expect(fallbacks).toHaveLength(4);
    expect(fallbacks.map((node) => node.getAttribute("data-title"))).toEqual([
      "Book Fallback",
      "Video Fallback",
      "Music Fallback",
      "Group Fallback",
    ]);
    // The title is painted from data-title; the card's own title line stays the single accessible copy.
    expect(rule(coverCss, ".fallback").length).toBeGreaterThan(0);
    expect(coverCss).toMatch(/\.fallback::after\s*\{[^}]*content:\s*attr\(data-title\)/);
  });

  it("switches to the fallback when an artwork image fails to load", () => {
    const { container } = render(<BookCard title="Broken Cover" author="A" coverUrl="/missing.jpg" />);
    expect(container.querySelector("[data-artwork-fallback]")).toBeNull();
    const img = container.querySelector("img");
    expect(img).not.toBeNull();
    fireEvent.error(img!);
    expect(container.querySelector("[data-artwork-fallback]")?.getAttribute("data-title")).toBe("Broken Cover");
  });
});
