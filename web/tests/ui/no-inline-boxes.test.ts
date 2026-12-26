// tests/ui/no-inline-boxes.test.ts — the repo-wide layout law behind the 24 Dec 2026 direction ("artwork is the
// interface, boxes and pills are not"): a feature screen or feature component does not draw its own bordered box,
// card fill or shadow with inline styles; it composes shared ui/ primitives instead. The one short allow list is the
// metadata editor's virtualized grid/table (EditorScreen), which is a real spreadsheet-like table and owns its grid
// geometry by design.
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const FEATURES = resolve(process.cwd(), "src/features");

/** Real tables only: the editor's virtualized metadata grid. Paths are relative to web/ for readable failures. */
const ALLOWED = new Set(["src/features/editor/screens/EditorScreen.tsx"]);

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = join(dir, entry);
    return statSync(path).isDirectory() ? files(path) : /\.(ts|tsx)$/.test(path) ? [path] : [];
  });
}

function withoutComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|[^:])\/\/.*$/gm, "$1");
}

const PATTERN = /\b(border|borderTop|borderBottom|borderLeft|borderRight|borderColor|borderRadius|background|backgroundColor|backgroundImage|boxShadow)\s*:/;

/** Every inline box declaration in a source string — the pure rule, tested on synthetic offenders below. */
export function inlineBoxDeclarations(source: string): string[] {
  return [...withoutComments(source).matchAll(new RegExp(PATTERN.source, "g"))].map((match) => match[0]);
}

describe("feature screens and components draw no inline boxes", () => {
  it("fails on a new inline border, card fill or shadow in a feature screen", () => {
    expect(inlineBoxDeclarations(`<div style={{ border: "1px solid var(--color-line)" }} />`)).toHaveLength(1);
    expect(inlineBoxDeclarations(`<div style={{ background: "var(--color-surface)" }} />`)).toHaveLength(1);
    expect(inlineBoxDeclarations(`<div style={{ boxShadow: "0 2px 8px black" }} />`)).toHaveLength(1);
    expect(inlineBoxDeclarations(`<div style={{ borderRadius: "var(--radius-8)", borderBottom: "1px solid" }} />`)).toHaveLength(2);
    expect(inlineBoxDeclarations(`<div style={{ display: "flex", gap: "var(--space-8)" }} />`)).toHaveLength(0);
  });

  it("carry no inline border, card fill or shadow declarations", () => {
    const offenders: string[] = [];
    for (const file of files(FEATURES)) {
      const rel = relative(resolve(process.cwd()), file).split("\\").join("/");
      // API response/request models may have a data field called `background`; the law is about inline styles in
      // screens and feature components, not about schema keys. Lint fixtures are deliberately violating snippets.
      if (ALLOWED.has(rel) || rel.includes("/api/") || rel.includes("/__lint_fixtures__/")) continue;
      const source = readFileSync(file, "utf8");
      for (const match of inlineBoxDeclarations(source)) {
        offenders.push(`${rel}: ${match}`);
      }
    }
    expect(offenders).toEqual([]);
  });

  it("keeps the allow list short and real (only existing files)", () => {
    expect([...ALLOWED]).toHaveLength(1);
    for (const rel of ALLOWED) {
      expect(statSync(resolve(process.cwd(), rel)).isFile(), `${rel} exists`).toBe(true);
      expect(rel).toContain("EditorScreen.tsx");
    }
  });
});
