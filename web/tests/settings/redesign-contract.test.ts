// Every redesigned screen shares the page-title, tab, button and empty-state primitives, and none paints its own
// bordered card or pill row. A source-level check because these are repo-wide layout laws (L2/L3) that a single
// component test on one screen would miss on the next one.
import { readFileSync, readdirSync } from "node:fs";
import { basename, join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const FEATURES = resolve(process.cwd(), "src/features");
const AREAS = ["settings", "theme", "auth", "import", "about", "activity"];

function screenFiles(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === "screens") {
        for (const file of readdirSync(path)) {
          if (file.endsWith(".tsx")) out.push(join(path, file));
        }
      } else {
        out.push(...screenFiles(path));
      }
    }
  }
  return out;
}

const files = AREAS.flatMap((area) => screenFiles(join(FEATURES, area)));

describe("redesigned settings, appearance, login, import, about and activity screens", () => {
  it("uses the shared PageTitle on every page screen", () => {
    const pages = files.filter((file) => basename(file) !== "CopyPanel.tsx");
    expect(pages.length).toBeGreaterThan(10);
    for (const file of pages) {
      const source = readFileSync(file, "utf8");
      expect(source, `${basename(file)} uses PageTitle`).toContain("<PageTitle");
      expect(source, `${basename(file)} has no ad-hoc h1 style`).not.toMatch(/Heading\s+level=\{1\}/);
    }
  });

  it("draws no bordered Card boxes or PillRow pills", () => {
    for (const file of files) {
      const source = readFileSync(file, "utf8");
      expect(source, `${basename(file)} has no Card`).not.toMatch(/<Card\b/);
      expect(source, `${basename(file)} has no PillRow`).not.toMatch(/PillRow/);
    }
  });

  it("has no long worded download button", () => {
    for (const file of files) {
      const source = readFileSync(file, "utf8");
      expect(source, `${basename(file)} does not word a download button`).not.toMatch(/>\s*Download plugin\s*</);
    }
  });
});
