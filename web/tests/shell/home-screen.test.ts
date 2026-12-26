import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { defaultTheme, themeBackground } from "../../src/lib/tokenMeta";

const indexHtml = readFileSync(join(process.cwd(), "index.html"), "utf8");
const shellCss = readFileSync(join(process.cwd(), "src/shell/AppShell.module.css"), "utf8");

describe("iPhone home-screen shell", () => {
  it("carries the standalone meta tags without dropping the existing install links", () => {
    expect(indexHtml).toContain('name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover"');
    expect(indexHtml).toContain('<meta name="apple-mobile-web-app-capable" content="yes" />');
    expect(indexHtml).toContain('<meta name="apple-mobile-web-app-status-bar-style" content="black-translucent" />');
    expect(indexHtml).toContain('<meta name="apple-mobile-web-app-title" content="Mochil" />');
    expect(indexHtml).toContain('<link rel="manifest" href="/manifest.webmanifest" />');
    expect(indexHtml).toContain('<link rel="apple-touch-icon" href="/assets/icons/apple-touch-icon.png" />');
    // nextapp.go rewrites this exact value; read it from the generated token source rather than repeating it.
    expect(indexHtml).toContain(`<meta name="theme-color" content="${themeBackground[defaultTheme]}" />`);
  });

  it("insets the shell and dock by the standalone safe-area insets", () => {
    expect(shellCss).toContain("padding-top: env(safe-area-inset-top, 0);");
    expect(shellCss).toContain("padding-left: env(safe-area-inset-left, 0);");
    expect(shellCss).toContain("padding-right: env(safe-area-inset-right, 0);");
    expect(shellCss).toContain("padding-bottom: env(safe-area-inset-bottom, 0);");
  });
});
