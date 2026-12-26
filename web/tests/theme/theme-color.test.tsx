import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { cleanup, render, waitFor } from "@testing-library/react";
import { ThemeProvider, useThemeContext } from "../../src/features/theme/ThemeContext";
import { themeBackground, themeBackgroundLight } from "../../src/lib/tokenMeta";

function Picker() {
  const { setPalette, setMode } = useThemeContext();
  return (
    <>
      <button onClick={() => setPalette("latte")}>latte</button>
      <button onClick={() => setPalette("mocha")}>mocha</button>
      <button onClick={() => setMode("light")}>light</button>
    </>
  );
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

beforeEach(() => {
  window.localStorage.clear();
  document.head.innerHTML = '<meta name="theme-color" content="#000000" />';
  vi.stubGlobal(
    "fetch",
    vi.fn(() => Promise.resolve({ ok: true, json: async () => ({ palette: "dusk", mode: "dark", account: "" }) } as Response)),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("keeps the browser theme colour on the palette and mode in use", async () => {
  const { getByText } = render(
    <ThemeProvider>
      <Picker />
    </ThemeProvider>,
  );

  await waitFor(() => expect(meta().getAttribute("content")).toBe(themeBackground.dusk));
  getByText("latte").click();
  await waitFor(() => expect(meta().getAttribute("content")).toBe(themeBackgroundLight.latte));
  getByText("mocha").click();
  await waitFor(() => expect(meta().getAttribute("content")).toBe(themeBackground.mocha));
  getByText("light").click();
  await waitFor(() => expect(meta().getAttribute("content")).toBe(themeBackground.mocha));
});
