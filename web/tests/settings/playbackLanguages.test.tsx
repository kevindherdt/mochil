import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PlaybackScreen } from "../../src/features/settings/screens/PlaybackScreen";

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

interface RecordedCall {
  url: URL;
  method: string;
  body?: unknown;
}

function installFetch(
  role: "user" | "administrator",
  showRows?: Record<string, unknown>[],
) {
  const calls: RecordedCall[] = [];
  let accountLanguages = {
    defaults: { audio_language: "", subtitle_language: "off" },
    shows: showRows ?? [
      {
        library: "tv",
        show: "Show A",
        title: "Show A",
        audio_language: "jpn",
        subtitle_language: "off",
      },
    ],
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
      const url = new URL(String(input), "http://localhost");
      const method = init.method ?? "GET";
      const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
      calls.push({ url, method, body });
      if (url.pathname === "/api/me") {
        return json({ id: role === "administrator" ? "owner" : "reader", username: role, role });
      }
      if (url.pathname === "/api/video-preferences" && method === "GET") {
        return json(accountLanguages);
      }
      if (url.pathname === "/api/video-preferences" && method === "PUT") {
        const patch = body as { audio_language: string; subtitle_language: string };
        accountLanguages = {
          ...accountLanguages,
          defaults: { audio_language: patch.audio_language, subtitle_language: patch.subtitle_language },
        };
        return json(accountLanguages);
      }
      if (url.pathname === "/api/video-preferences" && method === "DELETE") {
        accountLanguages = { ...accountLanguages, shows: [] };
        return new Response(null, { status: 204 });
      }
      if (url.pathname === "/api/settings" && method === "GET") {
        return json({
          playback: {
            audio_language: "eng",
            subtitle_language: "",
            wifi_quality: "maximum",
            mobile_quality: "high",
          },
        });
      }
      if (url.pathname === "/api/settings" && method === "PUT") {
        return json({ saved: true, applied: true, libraries: 0 });
      }
      if (url.pathname === "/api/playback-policy") {
        return json({ wifi_quality: "maximum", mobile_quality: "high" });
      }
      return new Response("not found", { status: 404 });
    }),
  );
  return calls;
}

function renderScreen() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <PlaybackScreen />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Settings Playback languages", () => {
  it("lets an ordinary account pick its languages and forget remembered shows without administrator panels", async () => {
    const calls = installFetch("user");
    renderScreen();
    expect(await screen.findByText("My languages")).toBeTruthy();
    expect(screen.queryByText("Quality")).toBeNull();
    expect(screen.queryByText("Server default languages")).toBeNull();

    const audioSelect = screen.getByLabelText("Audio language") as HTMLSelectElement;
    const subtitleSelect = screen.getByLabelText("Subtitles") as HTMLSelectElement;
    expect([...audioSelect.options].map((option) => option.textContent)).toContain("File default");
    expect([...subtitleSelect.options].map((option) => option.textContent)).toContain("Off");

    fireEvent.change(audioSelect, { target: { value: "ja" } });
    fireEvent.change(subtitleSelect, { target: { value: "en" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(calls.some((call) => call.url.pathname === "/api/video-preferences" && call.method === "PUT")).toBe(true),
    );
    const saved = calls.find((call) => call.url.pathname === "/api/video-preferences" && call.method === "PUT");
    expect(saved?.body).toEqual({ audio_language: "ja", subtitle_language: "en" });

    expect(await screen.findByText("Show A: Japanese, subtitles off")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Forget Show A/ }));
    await waitFor(() =>
      expect(calls.some((call) => call.url.pathname === "/api/video-preferences" && call.method === "DELETE")).toBe(
        true,
      ),
    );
    const forgotten = calls.find((call) => call.url.pathname === "/api/video-preferences" && call.method === "DELETE");
    expect(forgotten?.url.searchParams.get("library")).toBe("tv");
    expect(forgotten?.url.searchParams.get("show")).toBe("Show A");
  });

  it("keeps the server-wide defaults and quality limits for administrators as pick lists", async () => {
    const calls = installFetch("administrator");
    renderScreen();
    expect(await screen.findByText("My languages")).toBeTruthy();
    expect(await screen.findByText("Quality")).toBeTruthy();
    expect(screen.getByText("Server default languages")).toBeTruthy();
    const defaultAudio = screen.getByLabelText("Default audio language") as HTMLSelectElement;
    const defaultSubtitle = screen.getByLabelText("Default subtitle language") as HTMLSelectElement;
    expect([...defaultAudio.options].map((option) => option.textContent)).toContain("File default");
    expect([...defaultSubtitle.options].map((option) => option.textContent)).toContain("Off");
    expect(defaultAudio.value).toBe("en");

    fireEvent.change(defaultAudio, { target: { value: "nl" } });
    const saveButtons = screen.getAllByRole("button", { name: "Save" });
    fireEvent.click(saveButtons[saveButtons.length - 1]!);
    await waitFor(() =>
      expect(calls.some((call) => call.url.pathname === "/api/settings" && call.method === "PUT")).toBe(true),
    );
    const saved = calls.find((call) => call.url.pathname === "/api/settings" && call.method === "PUT");
    const playback = (saved?.body as { playback: Record<string, unknown> }).playback;
    expect(playback.audio_language).toBe("nl");
    expect(playback.wifi_quality).toBe("maximum");
  });

  it("canonicalizes stored language codes and shows readable remembered choices", async () => {
    installFetch("user");
    const originalFetch = globalThis.fetch;
    // Seed raw stored codes on the defaults response as an older server would.
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
        const url = new URL(String(input), "http://localhost");
        if (url.pathname === "/api/video-preferences" && (init.method ?? "GET") === "GET") {
          return json({
            defaults: { audio_language: "jpn", subtitle_language: "eng" },
            shows: [
              {
                library: "jellyfin-srv:conn1:view-tv",
                show: "series-1",
                title: "Hunter x Hunter",
                audio_language: "jpn",
                subtitle_language: "off",
              },
              {
                library: "tv",
                show: "Show A",
                title: "Show A",
                audio_language: "eng",
                subtitle_language: "spa",
              },
              {
                library: "movies",
                show: "film:film-1",
                title: "Overdrive",
                audio_language: "jpn",
                subtitle_language: "",
              },
              {
                library: "jellyfin-srv:conn1:view-tv",
                show: "series-2",
                audio_language: "jpn",
                subtitle_language: "off",
              },
            ],
          });
        }
        return originalFetch(input, init);
      }),
    );
    renderScreen();
    expect(await screen.findByText("My languages")).toBeTruthy();

    const audioSelect = screen.getByLabelText("Audio language") as HTMLSelectElement;
    const subtitleSelect = screen.getByLabelText("Subtitles") as HTMLSelectElement;
    expect(audioSelect.value).toBe("ja");
    expect(subtitleSelect.value).toBe("en");
    expect([...audioSelect.options].map((option) => option.textContent)).toContain("Japanese");
    expect([...audioSelect.options].map((option) => option.textContent)).not.toContain("jpn (current)");
    expect([...subtitleSelect.options].map((option) => option.textContent)).not.toContain("eng (current)");

    expect(await screen.findByText("Hunter x Hunter: Japanese, subtitles off")).toBeTruthy();
    expect(screen.getByText("Show A: English, subtitles Spanish")).toBeTruthy();
    expect(screen.getByText("Overdrive: Japanese")).toBeTruthy();
    expect(screen.getByText("Unknown show: Japanese, subtitles off")).toBeTruthy();
    expect(screen.queryByText(/series-1/)).toBeNull();
    expect(screen.queryByText(/series-2/)).toBeNull();
    expect(screen.queryByText(/film:film-1/)).toBeNull();

    const forget = screen.getByRole("button", { name: /Forget Hunter x Hunter/ });
    expect(forget.getAttribute("aria-label")).toContain("Forget Hunter x Hunter");
    expect(forget.parentElement?.textContent).toContain("Hunter x Hunter: Japanese, subtitles off");
    fireEvent.mouseEnter(forget);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip.textContent).toBe("Forget this remembered choice");
  });
});
