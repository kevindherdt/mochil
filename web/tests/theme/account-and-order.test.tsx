// The theme a browser shows has three sources (localStorage, the server's per-account answer, and the shipped default)
// and two of the knock-on failures were about *who* an answer belongs to and *in what order* writes land.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, render, waitFor } from "@testing-library/react";
import { ThemeProvider, useThemeContext } from "../../src/features/theme/ThemeContext";

function Probe() {
  const { palette, mode } = useThemeContext();
  return <span data-testid="theme">{`${palette}/${mode}`}</span>;
}

let puts: { palette: string; mode: string }[];

beforeEach(() => {
  window.localStorage.clear();
  puts = [];
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function stubServer(answer: { palette: string; mode: string; account?: string }) {
  vi.stubGlobal(
    "fetch",
    vi.fn((_url: string, init?: { method?: string; body?: string }) => {
      if (init?.method === "PUT") {
        puts.push(JSON.parse(init.body ?? "{}") as { palette: string; mode: string });
        return Promise.resolve({ ok: true, json: async () => ({}) } as Response);
      }
      return Promise.resolve({ ok: true, json: async () => answer } as Response);
    }),
  );
}

// A pick made on a shared browser must not outlive the sign-in that made it. Before the answer named its account,
// the first person to sign in owned the theme for everyone who followed on that device.
it("adopts the server's theme when the stored pick belongs to someone else", async () => {
  window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "mocha", mode: "dark", account: "alice" }));
  stubServer({ palette: "latte", mode: "light", account: "bob" });

  const { getByTestId } = render(
    <ThemeProvider>
      <Probe />
    </ThemeProvider>,
  );

  // The context and the attribute on <html> land in two different places — state during render, the attribute in
  // an effect after the commit — so on a loaded machine the render can be visible while the attribute is still the
  // old palette. Waiting on both keeps the assertion about the theme, not about how fast effects flush.
  await waitFor(() => {
    expect(getByTestId("theme").textContent).toBe("latte/light");
    expect(document.documentElement.dataset.palette).toBe("latte");
  });
});

// The other half: the same account's own pick is the more recent action, so it wins over the server's answer.
it("keeps the stored pick when it belongs to the same account", async () => {
  window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "mocha", mode: "dark", account: "bob" }));
  stubServer({ palette: "latte", mode: "light", account: "bob" });

  const { getByTestId } = render(
    <ThemeProvider>
      <Probe />
    </ThemeProvider>,
  );

  // One turn is enough for the fetch to resolve, so a later adoption would show here.
  await waitFor(() => expect(fetch).toHaveBeenCalled());
  expect(getByTestId("theme").textContent).toBe("mocha/dark");
});

// On a fresh browser GET /api/theme can land after the reader already picked a palette. The delayed answer must not
// undo the pick or replace what localStorage just recorded.
it("keeps a deliberate pick made while the theme request is in flight", async () => {
  let resolveGet!: (response: Response) => void;
  const pendingGet = new Promise<Response>((resolve) => {
    resolveGet = resolve;
  });
  vi.stubGlobal(
    "fetch",
    vi.fn((_url: string, init?: { method?: string; body?: string }) => {
      if (init?.method === "PUT") {
        puts.push(JSON.parse(init.body ?? "{}") as { palette: string; mode: string });
        return Promise.resolve({ ok: true, json: async () => ({}) } as Response);
      }
      return pendingGet;
    }),
  );

  function Picker() {
    const { setPalette } = useThemeContext();
    return <button onClick={() => setPalette("latte")}>latte</button>;
  }

  const { getByTestId, getByText } = render(
    <ThemeProvider>
      <Probe />
      <Picker />
    </ThemeProvider>,
  );
  await waitFor(() => expect(fetch).toHaveBeenCalled());

  getByText("latte").click();
  await waitFor(() => expect(getByTestId("theme").textContent).toBe("latte/light"));

  await act(async () => {
    resolveGet({ ok: true, json: async () => ({ palette: "mocha", mode: "dark", account: "bob" }) } as Response);
    await new Promise((resolve) => setTimeout(resolve, 10));
  });

  expect(getByTestId("theme").textContent).toBe("latte/light");
  expect(JSON.parse(window.localStorage.getItem("mochil:theme") ?? "null")).toMatchObject({
    palette: "latte",
    mode: "light",
  });
});

// Rapid picks: each PUT must leave only after the previous response, or a slow earlier write lands last and the
// setting silently reverts to the theme the reader moved away from.
it("sends theme writes one at a time, in the order they were made", async () => {
  window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "dusk", mode: "dark", account: "bob" }));
  const order: string[] = [];
  let release: (() => void) | undefined;
  vi.stubGlobal(
    "fetch",
    vi.fn((_url: string, init?: { method?: string; body?: string }) => {
      if (init?.method !== "PUT") {
        return Promise.resolve({ ok: true, json: async () => ({ palette: "dusk", mode: "dark", account: "bob" }) } as Response);
      }
      const body = JSON.parse(init.body ?? "{}") as { palette: string; mode: string };
      order.push(`start:${body.palette}`);
      puts.push(body);
      // Never settled until the test says so: a second write that starts anyway breaks the ordering rule.
      return new Promise<Response>((resolve) => {
        release = () => {
          order.push(`end:${body.palette}`);
          resolve({ ok: true } as Response);
        };
      });
    }),
  );

  function Picker() {
    const { setPalette } = useThemeContext();
    return (
      <>
        <button onClick={() => setPalette("mocha")}>one</button>
        <button onClick={() => setPalette("eink")}>two</button>
      </>
    );
  }

  const { getByText } = render(
    <ThemeProvider>
      <Picker />
    </ThemeProvider>,
  );
  await waitFor(() => expect(fetch).toHaveBeenCalled());

  getByText("one").click();
  await waitFor(() => expect(order).toContain("start:mocha"));
  // The second pick happens while the first write is still in flight — the race this ordering exists for.
  getByText("two").click();
  await waitFor(() => expect(order).toEqual(["start:mocha"]));
  expect(order).not.toContain("start:eink");

  release?.();
  await waitFor(() => expect(order).toContain("start:eink"));
  await waitFor(() => expect(order).toEqual(["start:mocha", "end:mocha", "start:eink"]));
  expect(puts).toEqual([
    { palette: "mocha", mode: "dark" },
    { palette: "eink", mode: "dark" },
  ]);
});
