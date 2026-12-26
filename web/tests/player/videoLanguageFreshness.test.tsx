import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {} from "../../src/app/router";

const hls = vi.hoisted(() => {
  const sources: string[] = [];
  const instances: FakeHls[] = [];
  class FakeHls {
    static isSupported() {
      return true;
    }
    static Events = {
      MEDIA_ATTACHED: "mediaAttached",
      MANIFEST_PARSED: "manifestParsed",
      FRAG_LOADED: "fragLoaded",
      ERROR: "error",
    };
    private attached = false;
    private handlers: Record<string, ((event: string, data: unknown) => void)[]> = {};
    attachMedia = vi.fn(() => {
      this.attached = true;
    });
    loadSource = vi.fn((url: string) => {
      sources.push(url);
    });
    destroy = vi.fn();
    emit = (event: string, data: unknown = {}) => {
      for (const listener of this.handlers[event] ?? []) listener(event, data);
    };
    on(event: string, listener: (event: string, data: unknown) => void) {
      (this.handlers[event] ??= []).push(listener);
      if (event === "mediaAttached" && this.attached) listener(event, {});
    }
    constructor() {
      instances.push(this);
    }
  }
  return { sources, instances, FakeHls };
});

vi.mock("../../src/lib/hls", () => ({
  loadHls: () => Promise.resolve(hls.FakeHls),
  nativeHlsSupport: () => false,
}));

const progressApi = vi.hoisted(() => ({
  fetchVideoProgress: vi.fn(),
  saveVideoProgress: vi.fn(),
  saveVideoSeek: vi.fn(),
}));

vi.mock("../../src/features/library/api/videoProgress", () => progressApi);

const { VideoDetailScreen } = await import("../../src/features/library/screens/VideoDetailScreen");
const { VideoPlayerScreen } = await import("../../src/features/library/screens/VideoPlayerScreen");
const { PlaybackScreen } = await import("../../src/features/settings/screens/PlaybackScreen");

function json(body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

interface Track {
  index: number;
  language: string;
  title: string;
  default?: boolean;
  text?: boolean;
}

interface ItemFixture {
  id: string;
  title: string;
  show: string;
  season: number;
  episode: number;
  audio: Track[];
  subtitles: Track[];
}

interface ShowChoice {
  library: string;
  title?: string;
  audio_language: string;
  subtitle_language: string;
}

interface FakePreferenceState {
  defaults: { audio_language: string; subtitle_language: string };
  shows: Map<string, ShowChoice>;
  putGate: Promise<void> | undefined;
}

interface FetchCall {
  url: URL;
  method: string;
  body?: unknown;
}

const items: Record<string, ItemFixture> = {
  ep1: {
    id: "ep1",
    title: "Pilot",
    show: "Show A",
    season: 1,
    episode: 1,
    audio: [
      { index: 1, language: "eng", title: "English", default: true },
      { index: 2, language: "jpn", title: "Japanese" },
    ],
    subtitles: [
      { index: 3, language: "eng", title: "English", text: true },
      { index: 5, language: "spa", title: "Spanish", text: true },
    ],
  },
  ep2: {
    id: "ep2",
    title: "Second",
    show: "Show A",
    season: 1,
    episode: 2,
    audio: [
      { index: 10, language: "eng", title: "English", default: true },
      { index: 11, language: "jpn", title: "Japanese" },
    ],
    subtitles: [
      { index: 12, language: "eng", title: "English", text: true },
      { index: 13, language: "spa", title: "Spanish", text: true },
    ],
  },
};

function languageCode(value: string): string {
  switch (value.trim().toLowerCase()) {
    case "jpn":
    case "japanese":
    case "ja":
      return "ja";
    case "eng":
    case "english":
    case "en":
      return "en";
    case "spa":
    case "spanish":
    case "es":
      return "es";
    default:
      return value.trim().toLowerCase();
  }
}

function preferenceFor(state: FakePreferenceState, show: string): ShowChoice {
  return (
    state.shows.get(show) ?? {
      library: "tv",
      audio_language: state.defaults.audio_language,
      subtitle_language: state.defaults.subtitle_language,
    }
  );
}

function resolvedView(item: ItemFixture, preference: ShowChoice): Record<string, unknown> {
  const wantedAudio = languageCode(preference.audio_language);
  const audio =
    item.audio.find((track) => wantedAudio !== "" && languageCode(track.language) === wantedAudio) ??
    item.audio.find((track) => track.default === true) ??
    item.audio[0];
  if (audio === undefined) throw new Error(`no audio track for ${item.id}`);
  const wantedSubtitle = languageCode(preference.subtitle_language);
  const subtitle =
    preference.subtitle_language === "" || preference.subtitle_language === "off" || wantedSubtitle === ""
      ? undefined
      : item.subtitles.find((track) => languageCode(track.language) === wantedSubtitle);
  return {
    id: item.id,
    title: item.title,
    show: item.show,
    season: item.season,
    episode: item.episode,
    revision: "rev-1",
    duration_seconds: 6000,
    hls_url: `/api/video-hls/tv/${item.id}/${audio.index}/index.m3u8`,
    audio_streams: item.audio,
    subtitle_streams: item.subtitles,
    preference_key: item.show,
    audio_track_index: audio.index,
    ...(subtitle === undefined ? {} : { subtitle_track_index: subtitle.index }),
  };
}

function deferred() {
  let resolve!: () => void;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function installFetch(state: FakePreferenceState) {
  const calls: FetchCall[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
      const url = new URL(String(input), "http://localhost");
      const method = init.method ?? "GET";
      const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
      calls.push({ url, method, body });
      if (url.pathname === "/api/me") {
        return json({ id: "reader", username: "reader", role: "user" });
      }
      if (url.pathname === "/api/videos" && method === "GET") {
        const requestedItem = url.searchParams.get("item");
        const show = url.searchParams.get("show");
        const selected =
          requestedItem !== null
            ? items[requestedItem] === undefined
              ? []
              : [items[requestedItem]!]
            : Object.values(items).filter((item) => show === null || item.show === show);
        const views = selected.map((item) => resolvedView(item, preferenceFor(state, item.show)));
        return json(views, { "X-Total-Count": String(views.length) });
      }
      if (url.pathname === "/api/video-preferences") {
        if (method === "GET") {
          return json({
            defaults: state.defaults,
            shows: [...state.shows.entries()].map(([show, choice]) => ({
              library: choice.library,
              show,
              title: choice.title,
              audio_language: choice.audio_language,
              subtitle_language: choice.subtitle_language,
            })),
          });
        }
        if (method === "PUT") {
          if (state.putGate !== undefined) await state.putGate;
          const patch = body as { audio_language?: string; subtitle_language?: string };
          const library = url.searchParams.get("library");
          const show = url.searchParams.get("show");
          if (library === null || show === null) {
            state.defaults = {
              audio_language: patch.audio_language ?? "",
              subtitle_language: patch.subtitle_language ?? "",
            };
          } else {
            const existing = state.shows.get(show) ?? {
              library,
              title: show === "film:movie-1" ? "Overdrive" : show,
              audio_language: "",
              subtitle_language: "",
            };
            state.shows.set(show, {
              ...existing,
              audio_language: patch.audio_language ?? existing.audio_language,
              subtitle_language: patch.subtitle_language ?? existing.subtitle_language,
            });
          }
          return json({
            effective: {},
            override: {},
            defaults: state.defaults,
            shows: [...state.shows.entries()].map(([show, choice]) => ({
              library: choice.library,
              show,
              title: choice.title,
              audio_language: choice.audio_language,
              subtitle_language: choice.subtitle_language,
            })),
          });
        }
        if (method === "DELETE") {
          const library = url.searchParams.get("library");
          const show = url.searchParams.get("show");
          if (library === null || show === null) {
            state.shows.clear();
          } else {
            const choice = state.shows.get(show);
            if (choice !== undefined && choice.library === library) state.shows.delete(show);
          }
          return new Response(null, { status: 204 });
        }
      }
      if (url.pathname.startsWith("/api/video-subtitles/")) {
        return new Response("WEBVTT\n", { status: 200, headers: { "Content-Type": "text/vtt" } });
      }
      if (url.pathname === "/api/settings") {
        return json({
          playback: {
            audio_language: "",
            subtitle_language: "",
            wifi_quality: "maximum",
            mobile_quality: "high",
          },
        });
      }
      if (url.pathname === "/api/playback-policy") {
        return json({ wifi_quality: "maximum", mobile_quality: "high" });
      }
      return new Response("not found", { status: 404 });
    }),
  );
  return calls;
}

function renderApp(initialEntry: string, state: FakePreferenceState) {
  const calls = installFetch(state);
  const root = createRootRoute({ component: () => <Outlet /> });
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/library/video/$libraryId/$itemId",
    component: VideoDetailScreen,
  });
  const play = createRoute({
    getParentRoute: () => root,
    path: "/play/$libraryId/$itemId",
    validateSearch: (search: Record<string, unknown>) =>
      search as { restart?: string; source?: string; audio?: string; subtitle?: string },
    component: VideoPlayerScreen,
  });
  const settings = createRoute({
    getParentRoute: () => root,
    path: "/settings/playback",
    component: PlaybackScreen,
  });
  const router = createRouter({
    routeTree: root.addChildren([detail, play, settings]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } });
  const view = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { ...view, calls, router, client };
}

async function navigateTo(router: unknown, to: string, params: Record<string, string>) {
  const navigate = (
    router as { navigate: (options: { to: string; params: Record<string, string> }) => Promise<void> }
  ).navigate.bind(router);
  await act(async () => {
    await navigate({ to, params });
  });
}

async function pickLanguageOnDetail(kind: "Audio" | "Subtitles", option: string) {
  fireEvent.click(screen.getByRole("button", { name: kind }));
  fireEvent.click(screen.getByRole("menuitemradio", { name: option }));
}

function putCalls(calls: FetchCall[]) {
  return calls.filter((call) => call.url.pathname === "/api/video-preferences" && call.method === "PUT");
}

function freshState(): FakePreferenceState {
  return {
    defaults: { audio_language: "", subtitle_language: "" },
    shows: new Map(),
    putGate: undefined,
  };
}

beforeEach(() => {
  hls.sources.length = 0;
  hls.instances.length = 0;
  progressApi.fetchVideoProgress.mockReset();
  progressApi.saveVideoProgress.mockReset();
  progressApi.saveVideoSeek.mockReset();
  progressApi.fetchVideoProgress.mockResolvedValue({ position_seconds: 0, duration_seconds: 6000, revision: 0 });
  progressApi.saveVideoProgress.mockResolvedValue(undefined);
  progressApi.saveVideoSeek.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Video language choices apply at once", () => {
  it("shows and plays episode 2's own new tracks right after picking languages on episode 1", async () => {
    const state = freshState();
    const { router } = renderApp("/library/video/tv/ep2", state);
    expect(await screen.findByText("Second")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("English");
    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("Off");

    await navigateTo(router, "/library/video/$libraryId/$itemId", { libraryId: "tv", itemId: "ep1" });
    expect(await screen.findByText("Pilot")).toBeTruthy();
    await pickLanguageOnDetail("Audio", "Japanese");
    await pickLanguageOnDetail("Subtitles", "Spanish");

    // Go straight back while the saves may still be finishing: the kept episode 2 answer is out of date.
    await navigateTo(router, "/library/video/$libraryId/$itemId", { libraryId: "tv", itemId: "ep2" });
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("Japanese"),
    );
    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("Spanish");

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() =>
      expect(hls.sources).toContain("/api/video-hls/tv/ep2/11/index.m3u8"),
    );
    expect(hls.sources).not.toContain("/api/video-hls/tv/ep2/10/index.m3u8");
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Spanish" }).getAttribute("aria-checked")).toBe("true");
  });

  it("keeps Off picked in the player when going Back and pressing Play", async () => {
    const state = freshState();
    state.defaults = { audio_language: "", subtitle_language: "eng" };
    const { router, calls } = renderApp("/library/video/tv/ep1", state);
    expect(await screen.findByText("Pilot")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("English");

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/tv/ep1/1/index.m3u8"));
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    await waitFor(() =>
      expect(putCalls(calls).some((call) => (call.body as { subtitle_language?: string }).subtitle_language === "off")).toBe(
        true,
      ),
    );

    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/library/video/tv/ep1"));
    await waitFor(() => expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("Off"));

    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/tv/ep1/1/index.m3u8"));
    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    expect(screen.getByRole("menuitemradio", { name: "Off" }).getAttribute("aria-checked")).toBe("true");
  });

  it("waits for a pending save before the player attaches any stream", async () => {
    const state = freshState();
    const gate = deferred();
    state.putGate = gate.promise;
    const { router } = renderApp("/library/video/tv/ep2", state);
    expect(await screen.findByText("Second")).toBeTruthy();

    await navigateTo(router, "/library/video/$libraryId/$itemId", { libraryId: "tv", itemId: "ep1" });
    expect(await screen.findByText("Pilot")).toBeTruthy();
    await pickLanguageOnDetail("Audio", "Japanese");
    await pickLanguageOnDetail("Subtitles", "Spanish");

    // Navigate to the player for episode 2 before either save has completed.
    await navigateTo(router, "/play/$libraryId/$itemId", { libraryId: "tv", itemId: "ep2" });
    await act(async () => {});
    expect(hls.sources).toEqual([]);
    expect(screen.queryByRole("button", { name: "Audio track" })).toBeNull();

    gate.resolve();
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/tv/ep2/11/index.m3u8"));
    expect(hls.sources).not.toContain("/api/video-hls/tv/ep2/10/index.m3u8");
  });

  it("does not reload the playing video because of a track pick's save or cache refresh", async () => {
    const state = freshState();
    state.defaults = { audio_language: "", subtitle_language: "eng" };
    renderApp("/play/tv/ep1", state);
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/tv/ep1/1/index.m3u8"));
    const video = document.querySelector("video");
    expect(video).not.toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Subtitles" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Off" }));
    await act(async () => {});
    expect(hls.sources).toEqual(["/api/video-hls/tv/ep1/1/index.m3u8"]);
    expect(document.querySelector("video")).toBe(video);

    // Switching audio intentionally re-attaches once to the chosen audio, never back to the old one.
    fireEvent.click(screen.getByRole("button", { name: "Audio track" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    await waitFor(() => expect(hls.sources).toContain("/api/video-hls/tv/ep1/2/index.m3u8"));
    await act(async () => {});
    expect(hls.sources).toEqual([
      "/api/video-hls/tv/ep1/1/index.m3u8",
      "/api/video-hls/tv/ep1/2/index.m3u8",
    ]);
  });

  it("applies saved My languages to a kept detail answer", async () => {
    const state = freshState();
    const { router, calls } = renderApp("/library/video/tv/ep2", state);
    expect(await screen.findByText("Second")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("English");

    await navigateTo(router, "/settings/playback", {});
    expect(await screen.findByText("My languages")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Audio language"), { target: { value: "ja" } });
    fireEvent.change(screen.getByLabelText("Subtitles"), { target: { value: "en" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(calls.some((call) => call.url.pathname === "/api/video-preferences" && call.method === "PUT")).toBe(
        true,
      ),
    );

    await navigateTo(router, "/library/video/$libraryId/$itemId", { libraryId: "tv", itemId: "ep2" });
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("Japanese"),
    );
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("English"),
    );
  });

  it("applies Forget and Forget all to a kept detail answer", async () => {
    const state = freshState();
    state.defaults = { audio_language: "", subtitle_language: "" };
    state.shows.set("Show A", {
      library: "tv",
      title: "Show A",
      audio_language: "ja",
      subtitle_language: "es",
    });
    const { router, calls } = renderApp("/library/video/tv/ep2", state);
    expect(await screen.findByText("Second")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("Japanese");

    await navigateTo(router, "/settings/playback", {});
    expect(await screen.findByText("Remembered choices")).toBeTruthy();
    expect(await screen.findByText("Show A: Japanese, subtitles Spanish")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Forget Show A/ }));
    await waitFor(() =>
      expect(calls.some((call) => call.url.pathname === "/api/video-preferences" && call.method === "DELETE")).toBe(
        true,
      ),
    );

    await navigateTo(router, "/library/video/$libraryId/$itemId", { libraryId: "tv", itemId: "ep2" });
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("English"),
    );
    expect(screen.getByRole("button", { name: "Subtitles" }).textContent).toContain("Off");

    // Pick again, then Forget all; the kept answer must also refresh.
    fireEvent.click(screen.getByRole("button", { name: "Audio" }));
    fireEvent.click(screen.getByRole("menuitemradio", { name: "Japanese" }));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("Japanese"),
    );
    await navigateTo(router, "/settings/playback", {});
    expect(await screen.findByText("Remembered choices")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Forget all" }));
    await waitFor(() =>
      expect(calls.filter((call) => call.method === "DELETE").length).toBeGreaterThanOrEqual(2),
    );
    await navigateTo(router, "/library/video/$libraryId/$itemId", { libraryId: "tv", itemId: "ep2" });
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Audio" }).textContent).toContain("English"),
    );
  });
});
