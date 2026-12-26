import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it } from "vitest";
import { themeBackground, themeBackgroundLight } from "../../src/lib/tokenMeta";

// The pre-paint script runs before the stylesheet arrives, so it carries its own copy of each palette's page
// background. Keep it in step with the generated maps (the same data the server writes into theme-color).
const html = readFileSync(resolve(process.cwd(), "index.html"), "utf8");
const script = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)]
  .map((match) => match[1] ?? "")
  .find((body) => body.includes("mochil:theme"));

function runPrePaint() {
  expect(script).toBeDefined();
  new Function(script!)();
}

function meta(): HTMLMetaElement {
  let tag = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (!tag) {
    tag = document.createElement("meta");
    tag.name = "theme-color";
    document.head.appendChild(tag);
  }
  return tag;
}

describe("index.html pre-paint theme colour", () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-palette");
    document.documentElement.removeAttribute("data-theme");
    document.documentElement.removeAttribute("data-account");
  });

  it("carries the same background maps as the generated token source", () => {
    const dark = /var themeBackgrounds = (\{[^}]*\});/.exec(html);
    const light = /var themeBackgroundsLight = (\{[^}]*\});/.exec(html);
    expect(dark).not.toBeNull();
    expect(light).not.toBeNull();
    expect(JSON.parse(dark![1] ?? "{}")).toEqual(themeBackground);
    expect(JSON.parse(light![1] ?? "{}")).toEqual(themeBackgroundLight);
  });

  it("repaints the browser theme colour for a stored light pick before styles load", () => {
    document.documentElement.dataset.account = "bob";
    const tag = meta();
    tag.setAttribute("content", themeBackground.dusk);
    window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "latte", mode: "light", account: "bob" }));

    runPrePaint();

    expect(tag.getAttribute("content")).toBe(themeBackgroundLight.latte);
  });

  it("repaints it for a dark pick too", () => {
    const tag = meta();
    tag.setAttribute("content", themeBackground.dusk);
    window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "kiln", mode: "dark", account: "" }));

    runPrePaint();

    expect(tag.getAttribute("content")).toBe(themeBackground.kiln);
  });
});
