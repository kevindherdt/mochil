// The KOReader plugin is built per account and answered as a zip, not JSON, so the client has its own path for it:
// a plain POST whose refusal (sync off, no public address) is the server's plain-text sentence and nothing else.
import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchKoReaderPlugin } from "../../src/features/settings/api/sync";

const realFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = realFetch;
});

describe("fetchKoReaderPlugin", () => {
  it("posts to the plugin endpoint and returns the archive", async () => {
    // A bytes body, not a jsdom Blob: handing a foreign Blob to Response throws "object.stream is not a
    // function" on the Node version CI runs, so this test passed here and failed there for a reason that had
    // nothing to do with the code under test.
    const archive = new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0x00]);
    const calls: { url: string; method: string }[] = [];
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(input), method: init?.method ?? "GET" });
      return new Response(archive, { status: 200, headers: { "Content-Type": "application/zip" } });
    }) as unknown as typeof fetch;

    // The archive, not JSON: the type and the bytes both survive. `instanceof Blob` said which class the
    // runtime's Blob happens to be, which differs between jsdom's and Node's.
    const result = await fetchKoReaderPlugin();
    expect(result.type).toBe("application/zip");
    expect((await result.arrayBuffer()).byteLength).toBe(archive.byteLength);
    expect(calls).toEqual([{ url: "/api/koreader/plugin.zip", method: "POST" }]);
  });

  it("shows the server's own sentence when it refuses", async () => {
    globalThis.fetch = vi.fn(async () =>
      new Response("The Mochil plugin requires built-in sync and public_url\n", { status: 501 }),
    ) as unknown as typeof fetch;

    await expect(fetchKoReaderPlugin()).rejects.toThrow("requires built-in sync and public_url");
  });

  it("says something usable when the refusal has no body", async () => {
    globalThis.fetch = vi.fn(async () => new Response("", { status: 500 })) as unknown as typeof fetch;
    await expect(fetchKoReaderPlugin()).rejects.toThrow("500");
  });
});
