// tests/lyana/lyana-chat.test.tsx — sending a message still streams and renders the reply after the redesign.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { LyanaScreen } from "../../src/features/lyana/screens/LyanaScreen";
import { PlayerProvider, usePlayer, type PlayerState } from "../../src/features/player/PlayerContext";

const json = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

describe("Lyana chat", () => {
  it("sends a typed message and renders the streamed answer through the flat transcript", async () => {
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        const encoder = new TextEncoder();
        controller.enqueue(encoder.encode('data: {"choices":[{"delta":{"content":"Hello "}}]}\n\n'));
        controller.enqueue(encoder.encode('data: {"choices":[{"delta":{"content":"back"}}]}\n\n'));
        controller.enqueue(encoder.encode("data: [DONE]\n\n"));
        controller.close();
      },
    });
    const fetchSpy = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      if (url === "/api/modules") {
        return json([{ id: "hermes", name: "Hermes", description: "", enabled: true, kinds: null }]);
      }
      if (url === "/api/hermes/status") return json({ configured: true });
      if (url === "/api/narration/status") {
        return json({ enabled: false, available: false, loaded: false, voice: "", voices: [], listen: false, manage: false });
      }
      if (url === "/api/avatar/models") return json({ models: [], selected: "", voices: {}, core: false });
      if (url.startsWith("/api/hermes/chats/")) return json({ messages: [] });
      if (url === "/api/hermes/chat" && method === "POST") {
        return new Response(stream, { status: 200, headers: { "Content-Type": "text/event-stream" } });
      }
      return new Response("not found", { status: 404 });
    });
    vi.stubGlobal("fetch", fetchSpy);

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <PlayerProvider>
          <LyanaScreen />
        </PlayerProvider>
      </QueryClientProvider>,
    );

    const input = await screen.findByLabelText("Message AI");
    fireEvent.change(input, { target: { value: "Tell me something" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    expect(await screen.findByText("Tell me something")).toBeTruthy();
    expect(await screen.findByText("Hello back")).toBeTruthy();

    const chatCall = fetchSpy.mock.calls.find(
      ([input, init]) => String(input) === "/api/hermes/chat" && (init?.method ?? "GET") === "POST",
    );
    expect(chatCall).toBeDefined();
    expect(JSON.parse(String(chatCall?.[1]?.body))).toMatchObject({ message: "Tell me something" });

    // The transcript is flat: no bubble element carries an inline border, fill or shadow.
    for (const node of document.querySelectorAll<HTMLElement>("[style]")) {
      expect(node.getAttribute("style") ?? "").not.toMatch(/border|background|box-shadow/i);
    }
  });

  it("renders square music recommendations with square artwork and plays them on click", async () => {
    vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
    vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        const encoder = new TextEncoder();
        controller.enqueue(
          encoder.encode(
            'event: hermes.cards\ndata: {"cards":[{"kind":"music","library":"music","id":"t1","title":"Lilac","subtitle":"Artist","stream_url":"/audio/music/t1/stream","artwork_url":"/cover/t1"}]}\n\n',
          ),
        );
        controller.enqueue(encoder.encode('data: {"choices":[{"delta":{"content":"Found it"}}]}\n\n'));
        controller.enqueue(encoder.encode("data: [DONE]\n\n"));
        controller.close();
      },
    });
    const fetchSpy = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      if (url === "/api/modules") {
        return json([{ id: "hermes", name: "Hermes", description: "", enabled: true, kinds: null }]);
      }
      if (url === "/api/hermes/status") return json({ configured: true });
      if (url === "/api/narration/status") {
        return json({ enabled: false, available: false, loaded: false, voice: "", voices: [], listen: false, manage: false });
      }
      if (url === "/api/avatar/models") return json({ models: [], selected: "", voices: {}, core: false });
      if (url.startsWith("/api/hermes/chats/")) return json({ messages: [] });
      if (url === "/api/hermes/chat" && method === "POST") {
        return new Response(stream, { status: 200, headers: { "Content-Type": "text/event-stream" } });
      }
      return new Response("not found", { status: 404 });
    });
    vi.stubGlobal("fetch", fetchSpy);

    let current: PlayerState | undefined;
    function Probe() {
      current = usePlayer();
      return null;
    }
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <PlayerProvider>
          <LyanaScreen />
          <Probe />
        </PlayerProvider>
      </QueryClientProvider>,
    );

    const input = await screen.findByLabelText("Message AI");
    fireEvent.change(input, { target: { value: "play something" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    expect(await screen.findByText("Found it")).toBeTruthy();
    const card = await screen.findByRole("button", { name: /Lilac/ });
    expect(card.querySelector('[data-artwork-ratio="1x1"]')).toBeTruthy();

    fireEvent.click(card);
    await waitFor(() => expect(current?.track?.id).toBe("t1"));
    expect(current?.track).toMatchObject({
      libraryId: "music",
      title: "Lilac",
      streamUrl: "/audio/music/t1/stream",
    });
  });
});
