import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ui = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "src", "ui");
const stripComments = (css: string) => css.replace(/\/\*[\s\S]*?\*\//g, "");
const railCss = stripComments(readFileSync(join(ui, "Rail.module.css"), "utf8"));
const pillRowCss = stripComments(readFileSync(join(ui, "PillRow.module.css"), "utf8"));

describe("shared rows have no edge fade", () => {
  it("leaves no mask or gradient on the rail in any theme", () => {
    expect(railCss).not.toMatch(/(?:-webkit-)?mask(?:-image)?\s*:/);
    expect(railCss).not.toMatch(/linear-gradient\(/);
  });

  it("leaves no mask or gradient on the pill row", () => {
    expect(pillRowCss).not.toMatch(/(?:-webkit-)?mask(?:-image)?\s*:/);
    expect(pillRowCss).not.toMatch(/linear-gradient\(/);
  });
});
