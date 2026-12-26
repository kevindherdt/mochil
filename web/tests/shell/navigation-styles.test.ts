// tests/shell/navigation-styles.test.ts — pins the approved 24 Dec 2026 navigation and control styling that the
// visual baselines cannot reach (the gallery only draws primitives, not the shell's glass/fallback rules).
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const src = (path: string) => readFileSync(join(process.cwd(), "src", path), "utf8");

describe("sidebar surface", () => {
  const shellCss = src("shell/AppShell.module.css");
  const sidebarCss = src("shell/Sidebar.module.css");

  it("has no border or shadow on the navigation surface", () => {
    const sidebarBlock = shellCss.match(/\.sidebar\s*\{[^}]*\}/s)?.[0] ?? "";
    expect(sidebarBlock).not.toContain("border-right");
    expect(sidebarBlock).not.toContain("box-shadow");
    expect(sidebarCss).not.toContain("box-shadow");
  });

  it("uses the display font for the brand, 42px+ rows and a soft active fill without an accent bar", () => {
    expect(sidebarCss).toMatch(/\.brand\s*\{[^}]*font-family:\s*var\(--font-display\)/s);
    expect(sidebarCss).toMatch(/\.place\s*\{[^}]*min-height:\s*var\(--chrome-touch-min\)/s);
    expect(sidebarCss).toMatch(/\.place\.active\s*\{[^}]*background:\s*var\(--color-raised\)/s);
    expect(sidebarCss).toMatch(/\.place\.active\s*\{[^}]*color:\s*var\(--color-text\)/s);
    expect(sidebarCss).toMatch(/\.place\.active svg\s*\{[^}]*color:\s*var\(--color-accent\)/s);
    expect(sidebarCss).not.toContain("::before");
    expect(sidebarCss).not.toMatch(/text-transform:\s*uppercase/);
  });
});

describe("dock and mini player glass", () => {
  const shellCss = src("shell/AppShell.module.css");
  const dockCss = src("shell/Dock.module.css");

  it("is full width glass at 90% nav opacity with a 22px blur and a solid fallback", () => {
    expect(shellCss).toMatch(/\.dock,\s*\.player\s*\{[^}]*background:\s*var\(--color-nav\)/s);
    expect(shellCss).toContain("@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)))");
    expect(shellCss).toContain("background: color-mix(in srgb, var(--color-nav) 90%, transparent)");
    expect(shellCss).toContain("backdrop-filter: blur(var(--glass-blur)) saturate(var(--glass-saturation))");
    expect(shellCss).toMatch(/--glass-blur:\s*22px/);
    expect(shellCss).toContain("prefers-reduced-transparency: reduce");
    expect(shellCss).toMatch(/:root\[data-palette="eink"\]\s+\.dock/);
    expect(shellCss).not.toMatch(/\.dock\s*\{[^}]*border-top/s);
    expect(shellCss).not.toMatch(/\.player\s*\{[^}]*border-top/s);
  });

  it("gives dock labels a 65/35 mix at size 12 and only the active icon the accent", () => {
    expect(dockCss).toContain("color: color-mix(in srgb, var(--color-text) 65%, var(--color-muted))");
    expect(dockCss).toMatch(/\.place\s*\{[^}]*font-size:\s*var\(--font-size-12\)/s);
    expect(dockCss).toMatch(/\.place\.active\s*\{[^}]*color:\s*var\(--color-text\)/s);
    expect(dockCss).toMatch(/\.place\.active svg\s*\{[^}]*color:\s*var\(--color-accent\)/s);
  });

  it("keeps the mini player controls and the video scrubber on 44px touch areas with slim bars", () => {
    const miniCss = src("ui/MiniPlayerBar.module.css");
    const seekCss = src("ui/SeekSlider.module.css");
    const videoCss = src("ui/VideoPlayerSurface.module.css");
    expect(miniCss).toMatch(/\.open\s*\{[^}]*min-height:\s*var\(--chrome-touch-min\)/s);
    expect(miniCss).toMatch(/\.volume\s*\{[^}]*height:\s*var\(--chrome-touch-min\)/s);
    expect(miniCss).not.toContain("border-top: 1px solid");
    expect(seekCss).toMatch(/\.wrap\s*\{[^}]*height:\s*var\(--chrome-touch-min\)/s);
    expect(seekCss).toMatch(/\.track\s*\{[^}]*height:\s*var\(--space-4\)/s);
    expect(videoCss).toMatch(/--scrubber-hit:\s*var\(--chrome-touch-min\)/);
    expect(videoCss).toMatch(/--scrubber-height:\s*6px/);
  });
});

describe("button styles", () => {
  const css = src("ui/Button.module.css");
  const iconCss = src("ui/IconButton.module.css");

  it("keeps one filled primary, a borderless soft secondary, and 44px icon buttons", () => {
    expect(css).toMatch(/\.primary\s*\{[^}]*background:\s*var\(--color-accent\)[^}]*color:\s*var\(--color-accent-ink\)/s);
    expect(css).toMatch(/\.secondary\s*\{[^}]*background:\s*var\(--color-raised\)[^}]*color:\s*var\(--color-text\)/s);
    expect(css).not.toMatch(/\.secondary\s*\{[^}]*border-color/s);
    expect(css).toMatch(/\.button:focus-visible\s*\{[^}]*outline:/s);
    expect(iconCss).toMatch(/\.button\s*\{[^}]*width:\s*var\(--chrome-touch-min\)/s);
    expect(iconCss).toMatch(/\.button\s*\{[^}]*height:\s*var\(--chrome-touch-min\)/s);
  });
});
