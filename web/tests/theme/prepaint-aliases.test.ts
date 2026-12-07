import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { paletteAliases } from "../../src/lib/tokenMeta";

// The pre-paint script in index.html runs before any module loads, so it carries its own copy of the alias map.
describe("index.html pre-paint aliases", () => {
  it("matches the generated paletteAliases", () => {
    const html = readFileSync(resolve(process.cwd(), "index.html"), "utf8");
    const match = /var aliases = (\{[^}]*\});/.exec(html);
    expect(match).not.toBeNull();
    expect(JSON.parse(match![1] ?? "")).toEqual(paletteAliases);
  });
});
