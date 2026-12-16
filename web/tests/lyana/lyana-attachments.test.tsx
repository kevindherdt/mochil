import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { LyanaScreen } from "../../src/features/lyana/screens/LyanaScreen";
import { PlayerProvider } from "../../src/features/player/PlayerContext";

const json = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

describe("Lyana attachments", () => {
  it("rejects an oversized file before reading it and explains why", async () => {
    const readAsDataURL = vi.fn();
    class MockFileReader {
      result: string | null = null;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      readAsDataURL = readAsDataURL;
    }
    vi.stubGlobal("FileReader", MockFileReader);
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/modules") {
          return json([{ id: "hermes", name: "Hermes", description: "", enabled: true, kinds: null }]);
        }
        if (url === "/api/hermes/status") return json({ configured: true });
        if (url === "/api/narration/status") {
          return json({ enabled: false, available: false, loaded: false, voice: "", voices: [], listen: false, manage: false });
        }
        if (url.startsWith("/api/hermes/chats")) return json({ messages: [] });
        return json({});
      }),
    );

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <PlayerProvider>
          <LyanaScreen />
        </PlayerProvider>
      </QueryClientProvider>,
    );

    const input = (await screen.findByLabelText("Choose a file to attach")) as HTMLInputElement;
    const file = new File(["x"], "huge.png", { type: "image/png" });
    Object.defineProperty(file, "size", { value: (6 << 20) + 1 });
    fireEvent.change(input, { target: { files: [file] } });

    await waitFor(() => expect(screen.getByText(/larger than 6 MB/i)).toBeTruthy());
    expect(readAsDataURL).not.toHaveBeenCalled();
    expect(screen.queryByText("huge.png")).toBeNull();
  });
});
