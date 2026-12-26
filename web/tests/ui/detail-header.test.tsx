// tests/ui/detail-header.test.tsx — the shared detail header (24 Dec 2026 redesign).
//
// Covers the three backdrop fallbacks (real backdrop, blurred poster, theme gradient), the readable-scrim and
// e-ink-flat CSS contract, the long-description More disclosure, and the loading skeleton sharing the final
// page's geometry so nothing jumps.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { DetailHeader, DetailHeaderSkeleton } from "../../src/ui/DetailHeader";

afterEach(cleanup);

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(join(here, "..", "..", "src", "ui", "DetailHeader.module.css"), "utf8");

function rule(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = css.match(new RegExp(`${escaped}\\s*\\{([^}]*)\\}`));
  if (!match) throw new Error(`missing rule ${selector}`);
  return match[1] ?? "";
}

const longDescription =
  "A translator returns to the island where she learned to speak, and finds that nobody there will say her name. " +
  "The harbour freezes, the phones go quiet, and every letter that arrives seems addressed to somebody else.";

describe("DetailHeader artwork fallbacks", () => {
  it("prefers the item's real backdrop when the API sends one", () => {
    const { container } = render(
      <DetailHeader
        title="Winter Grammar"
        backdropUrl="/api/video-artwork/tv/s1?kind=backdrop"
        posterUrl="/api/video-artwork/tv/s1"
      />,
    );
    expect(container.querySelector('[data-detail-backdrop="image"]')).not.toBeNull();
    expect(container.querySelector('[data-detail-backdrop-image]')?.getAttribute("src")).toBe(
      "/api/video-artwork/tv/s1?kind=backdrop",
    );
    expect(container.querySelector("[data-detail-backdrop-poster]")).toBeNull();
    expect(container.querySelector("[data-detail-backdrop-gradient]")).toBeNull();
  });

  it("falls back to a strongly blurred, darkened copy of the poster when there is no backdrop", () => {
    const { container } = render(<DetailHeader title="Dune" posterUrl="/api/video-artwork/films/movie-1" />);
    const backdrop = container.querySelector('[data-detail-backdrop="poster"]');
    expect(backdrop).not.toBeNull();
    const image = container.querySelector("[data-detail-backdrop-poster]");
    expect(image?.getAttribute("src")).toBe("/api/video-artwork/films/movie-1");
    expect(image?.className).toMatch(/backdropPoster/);
    expect(rule(".backdropPoster")).toMatch(/filter:\s*blur\(/);
    expect(rule(".backdropPoster")).toMatch(/transform:\s*scale\(/);
  });

  it("falls back to a theme gradient when the item has no artwork at all", () => {
    const { container } = render(<DetailHeader title="No Artwork Yet" posterUrl="" />);
    expect(container.querySelector('[data-detail-backdrop="gradient"]')).not.toBeNull();
    expect(container.querySelector("[data-detail-backdrop-gradient]")).not.toBeNull();
    expect(container.querySelector("[data-detail-backdrop-image]")).toBeNull();
    expect(container.querySelector("[data-detail-backdrop-poster]")).toBeNull();
    expect(rule(".backdropGradient")).toMatch(/linear-gradient\([^)]*var\(--color-/);
  });

  it("falls back from a failed backdrop image to the poster", () => {
    const { container } = render(
      <DetailHeader
        title="Winter Grammar"
        backdropUrl="/broken-backdrop"
        posterUrl="/poster.jpg"
      />,
    );
    fireEvent.error(container.querySelector("[data-detail-backdrop-image]")!);
    expect(container.querySelector('[data-detail-backdrop="poster"]')).not.toBeNull();
    expect(container.querySelector("[data-detail-backdrop-poster]")?.getAttribute("src")).toBe("/poster.jpg");
  });

  it("draws no media-type badge on the detail poster, while shelf cards keep theirs", () => {
    const { container } = render(<DetailHeader title="Dune" posterUrl="/poster.jpg" />);
    const poster = container.querySelector("[data-detail-poster]");
    expect(poster).not.toBeNull();
    expect(poster?.querySelector("[data-kind-glyph]")).toBeNull();
  });
});

describe("DetailHeader readability and e-ink", () => {
  it("draws white text over a scrim of at least 82% elev-rgb so white covers and light themes stay readable", () => {
    const scrim = rule(".scrim");
    const alpha = /background-color:\s*rgb\(var\(--elev-rgb\)\s*\/\s*(\d+)%\)/.exec(scrim);
    expect(alpha).not.toBeNull();
    expect(Number(alpha?.[1])).toBeGreaterThanOrEqual(82);
    expect(rule(".hero")).toMatch(/color:\s*#fff/);
    expect(rule(".scrim")).toMatch(/linear-gradient\(to top,\s*var\(--color-bg\)/);
    // Any opacity below 1 drops white-on-scrim text under 4.5:1 over a white cover in the light theme.
    const opacityOf = (selector: string): number => {
      const match = /opacity:\s*([\d.]+)/.exec(rule(selector));
      return match === null ? 1 : Number(match[1]);
    };
    expect(opacityOf(".facts")).toBe(1);
    expect(opacityOf(".sep")).toBe(1);
  });

  it("reserves a top band for the back control and a 44px target for More", () => {
    expect(rule(".hero")).toMatch(/padding:\s*calc\(var\(--chrome-touch-min\)\s*\+\s*var\(--space-24\)\)/);
    expect(css).toMatch(
      /@container \(min-width: 600px\)[\s\S]*\.hero\s*\{[^}]*padding:\s*calc\(var\(--chrome-touch-min\)/,
    );
    const backZ = Number(/z-index:\s*(\d+)/.exec(rule(".back"))?.[1] ?? 0);
    const detZ = Number(/z-index:\s*(\d+)/.exec(rule(".det"))?.[1] ?? 0);
    expect(backZ).toBeGreaterThan(detZ);
    expect(rule(".more")).toMatch(/min-width:\s*var\(--chrome-touch-min\)/);
    expect(rule(".more")).toMatch(/min-height:\s*var\(--chrome-touch-min\)/);
  });

  it("keeps e-ink flat: no backdrop, scrim gradient, blur or shadow", () => {
    expect(css).toMatch(/:root\[data-palette="eink"\] \.backdrop\s*\{[^}]*display:\s*none/);
    expect(css).toMatch(/:root\[data-palette="eink"\] \.scrim\s*\{[^}]*background:\s*none/);
    expect(css).toMatch(/:root\[data-palette="eink"\] \.hero\s*\{[^}]*color:\s*var\(--color-text\)/);
    expect(css).not.toMatch(/box-shadow/);
    expect(css).not.toMatch(/animation:/);
    expect(css).not.toMatch(/transition:/);
  });

  it("sets the display title at 36 phone and 44 desktop by container query", () => {
    expect(rule(".title")).toMatch(/font-family:\s*var\(--font-display\)/);
    expect(rule(".title")).toMatch(/font-size:\s*var\(--font-size-36\)/);
    expect(css).toMatch(/@container \(min-width: 600px\)[\s\S]*\.title\s*\{[^}]*font-size:\s*var\(--font-size-44\)/);
  });
});

describe("DetailHeader e-ink", () => {
  it("gives the More menu trigger the same on-artwork colours as the icon buttons in the hero", () => {
    expect(rule(".hero")).toMatch(/--menu-trigger-color:\s*#fff/);
    expect(rule(".hero")).toMatch(/--menu-trigger-hover-color:\s*#fff/);
    expect(rule(".hero")).toMatch(/--menu-trigger-hover:\s*color-mix\(/);
    expect(css).toMatch(
      /:root\[data-palette="eink"\] \.hero\s*\{[^}]*--menu-trigger-color:\s*var\(--color-muted\)/s,
    );
    expect(css).toMatch(
      /:root\[data-palette="eink"\] \.hero\s*\{[^}]*--menu-trigger-hover-color:\s*var\(--color-text\)/s,
    );
  });
});

describe("DetailHeader hero variant", () => {
  it("hides the framed poster while keeping the artwork backdrop, title, facts and primary action", () => {
    const { container } = render(
      <DetailHeader
        showPoster={false}
        title="Winter Grammar"
        facts={[<span key="left">24 min left</span>]}
        backdropUrl="/backdrop.jpg"
        posterUrl="/poster.jpg"
        actions={<button type="button">Play</button>}
      />,
    );
    expect(container.querySelector("[data-detail-poster]")).toBeNull();
    expect(container.querySelector('[data-detail-backdrop="image"]')).not.toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: "Winter Grammar" })).toBeTruthy();
    expect(screen.getByText("24 min left")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Play" })).toBeTruthy();
  });
});

describe("DetailHeader description and facts", () => {
  it("shows one facts line and adds a More control only when the description is long", () => {
    const { rerender } = render(
      <DetailHeader title="Dune" facts={[<span key="year">2024</span>, <span key="res">1080p</span>]} description="Short." />,
    );
    expect(screen.getByText("2024")).toBeTruthy();
    expect(screen.getByText("1080p")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "More" })).toBeNull();

    rerender(<DetailHeader title="Dune" description={longDescription} />);
    const more = screen.getByRole("button", { name: "More" });
    expect(more.getAttribute("aria-expanded")).toBe("false");
    expect(more.getAttribute("aria-controls")).toBe(screen.getByText(longDescription).id);
    fireEvent.click(more);
    expect(screen.getByRole("button", { name: "Less" }).getAttribute("aria-expanded")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "Less" }));
    expect(screen.getByRole("button", { name: "More" }).getAttribute("aria-expanded")).toBe("false");
  });
});

describe("DetailHeader loading shape", () => {
  it("reserves the same hero, poster and action geometry as the final header", () => {
    const { container: final } = render(
      <DetailHeader
        title="Dune"
        facts={[<span key="year">2024</span>]}
        description="Short."
        posterUrl="/poster.jpg"
        onBack={() => {}}
        actions={<button type="button">P</button>}
      />,
    );
    const finalHero = final.querySelector("[data-detail-header] section")!;
    const finalDet = finalHero.querySelector("section > div:last-child") ?? finalHero.querySelector("[class*='det']")!;
    const finalPoster = final.querySelector("[data-detail-poster]");
    cleanup();
    const { container: skeleton } = render(<DetailHeaderSkeleton options />);
    const skeletonHero = skeleton.querySelector("[data-detail-skeleton] section")!;
    expect(skeletonHero.className).toBe(finalHero.className);
    expect(skeletonHero.querySelector("[data-detail-skeleton] section")?.className).toBeUndefined();
    expect(skeletonHero.querySelectorAll("[class*='poster']").length).toBeGreaterThan(0);
    expect(skeletonHero.querySelectorAll("[class*='Skeleton'], [class*='skeleton']").length).toBeGreaterThan(4);
    // The More disclosure's 44px row is reserved too, so a long description never pushes the actions down on load.
    expect(skeleton.querySelector("[data-detail-more-skeleton]")).not.toBeNull();
    expect(rule(".moreSkeleton")).toMatch(/height:\s*var\(--chrome-touch-min\)/);
    expect(finalPoster).not.toBeNull();
    expect(finalDet).not.toBeNull();
  });
});
