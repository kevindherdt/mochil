import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AssistantScreen } from "../../src/features/settings/screens/AssistantScreen";
import { fetchAssistantSettings, saveAssistantSettings, testAssistant } from "../../src/features/settings/api/assistant";

function jsonResponse(body: unknown): Response {
  return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("assistant settings API", () => {
  it("merges the hermes edit into a freshly fetched document", async () => {
    const initialDocument = {
      modules: { a: true },
      libraries: [{ id: "one" }],
      hermes: { url: "http://old/v1", model: "old", name: "Old", key_configured: true },
    };
    const freshDocument = {
      modules: { a: false },
      libraries: [{ id: "two" }],
      hermes: { url: "http://other-tab/v1", model: "other", name: "Other", key_configured: true },
    };
    let gets = 0;
    const puts: Record<string, unknown>[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string, init?: RequestInit) => {
        if (init?.method === "PUT") {
          puts.push(JSON.parse(String(init.body)) as Record<string, unknown>);
          return Promise.resolve(jsonResponse({ saved: true, applied: false, libraries: 0 }));
        }
        if (url === "/api/settings") {
          gets += 1;
          return Promise.resolve(jsonResponse(gets === 1 ? initialDocument : freshDocument));
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      }),
    );

    const initial = await fetchAssistantSettings();
    await saveAssistantSettings(initial, { url: "http://new/v1", model: "new-model", name: "New", key: "" });

    expect(gets).toBe(2);
    expect(puts).toHaveLength(1);
    expect(puts[0]).toEqual({
      modules: { a: false },
      libraries: [{ id: "two" }],
      hermes: { url: "http://new/v1", model: "new-model", name: "New" },
    });
  });

  it("sends the typed url and key when testing and reports the server's message", async () => {
    const bodies: Record<string, unknown>[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          bodies.push(JSON.parse(String(init.body)) as Record<string, unknown>);
          return Promise.resolve(jsonResponse({ ok: false, message: "Nothing answered at that address" }));
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      }),
    );

    const result = await testAssistant({ url: "http://typed:8642/v1", key: "typed-key" });

    expect(bodies).toEqual([{ url: "http://typed:8642/v1", key: "typed-key" }]);
    expect(result).toEqual({ ok: false, message: "Nothing answered at that address" });
  });
});

describe("AssistantScreen", () => {
  it("tests the typed endpoint and shows the server's failure message", async () => {
    const testBodies: Record<string, unknown>[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string, init?: RequestInit) => {
        if (url === "/api/settings" && (init?.method ?? "GET") === "GET") {
          return Promise.resolve(
            jsonResponse({
              hermes: { url: "http://saved:8642/v1", model: "saved-model", name: "Saved", key_configured: true },
            }),
          );
        }
        if (url === "/api/hermes/test" && init?.method === "POST") {
          testBodies.push(JSON.parse(String(init.body)) as Record<string, unknown>);
          return Promise.resolve(jsonResponse({ ok: false, message: "Nothing answered at that address" }));
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      }),
    );

    render(<AssistantScreen />);
    const address = (await screen.findByLabelText("Address")) as HTMLInputElement;
    const key = screen.getByLabelText("API key") as HTMLInputElement;
    fireEvent.change(address, { target: { value: "http://typed:8642/v1" } });
    fireEvent.change(key, { target: { value: "typed-key" } });
    fireEvent.click(screen.getByRole("button", { name: "Test connection" }));

    await screen.findByText("Nothing answered at that address");
    expect(testBodies).toEqual([{ url: "http://typed:8642/v1", key: "typed-key" }]);
  });

  it("saves against a fresh document so changes made in another tab survive", async () => {
    const initialDocument = {
      modules: { a: true },
      libraries: [{ id: "one" }],
      hermes: { url: "http://old/v1", model: "old", name: "Old", key_configured: true },
    };
    const freshDocument = {
      modules: { a: false },
      libraries: [{ id: "two" }],
      hermes: { url: "http://other-tab/v1", model: "other", name: "Other", key_configured: true },
    };
    let gets = 0;
    const puts: Record<string, unknown>[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string, init?: RequestInit) => {
        if (url === "/api/settings" && init?.method === "PUT") {
          puts.push(JSON.parse(String(init.body)) as Record<string, unknown>);
          return Promise.resolve(jsonResponse({ saved: true, applied: false, libraries: 0 }));
        }
        if (url === "/api/settings") {
          gets += 1;
          return Promise.resolve(jsonResponse(gets === 1 ? initialDocument : freshDocument));
        }
        return Promise.resolve(new Response("not found", { status: 404 }));
      }),
    );

    render(<AssistantScreen />);
    const address = (await screen.findByLabelText("Address")) as HTMLInputElement;
    fireEvent.change(address, { target: { value: "http://new/v1" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(puts).toHaveLength(1));
    expect(puts[0]).toMatchObject({
      modules: { a: false },
      libraries: [{ id: "two" }],
      hermes: { url: "http://new/v1", model: "old", name: "Old" },
    });
  });
});
