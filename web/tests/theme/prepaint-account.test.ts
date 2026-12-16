import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it } from "vitest";

const html = readFileSync(resolve(process.cwd(), "index.html"), "utf8");
const script = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)]
  .map((match) => match[1] ?? "")
  .find((body) => body.includes("mochil:theme"));

function runPrePaint() {
  expect(script).toBeDefined();
  new Function(script!)();
}

describe("index.html pre-paint account check", () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-palette");
    document.documentElement.removeAttribute("data-theme");
    document.documentElement.removeAttribute("data-account");
  });

  it("applies a stored pick that belongs to the signed-in account", () => {
    document.documentElement.dataset.account = "bob";
    document.documentElement.dataset.palette = "mocha";
    document.documentElement.dataset.theme = "dark";
    window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "latte", mode: "light", account: "bob" }));

    runPrePaint();

    expect(document.documentElement.dataset.palette).toBe("latte");
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("keeps the server-written theme when the stored pick belongs to someone else", () => {
    document.documentElement.dataset.account = "alice";
    document.documentElement.dataset.palette = "latte";
    document.documentElement.dataset.theme = "light";
    window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "mocha", mode: "dark", account: "bob" }));

    runPrePaint();

    expect(document.documentElement.dataset.palette).toBe("latte");
    expect(document.documentElement.dataset.theme).toBe("light");
  });
});
