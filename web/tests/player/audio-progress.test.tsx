import { act, cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PlayerProvider, usePlayer, type NowPlayingTrack } from "../../src/features/player/PlayerContext";

function track(id: string, libraryId = "podcasts", extra: Partial<NowPlayingTrack> = {}): NowPlayingTrack {
  return { id, libraryId, title: id, subtitle: "", coverUrl: "", streamUrl: `/stream/${id}`, ...extra };
}

function audioElement(container: HTMLElement): HTMLAudioElement {
  return container.querySelector("audio")!;
}

function setMedia(audio: HTMLAudioElement, currentTime: number, duration: number): void {
  Object.defineProperty(audio, "currentTime", { configurable: true, writable: true, value: currentTime });
  Object.defineProperty(audio, "duration", { configurable: true, writable: true, value: duration });
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

interface FetchCall {
  path: string;
  method: string;
  body: Record<string, unknown> | undefined;
}

function stubFetch(responder: (call: FetchCall, index: number) => Response | Promise<Response>): ReturnType<typeof vi.fn> {
  const fetchSpy = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input);
    const method = init?.method ?? "GET";
    const body =
      typeof init?.body === "string" ? (JSON.parse(init.body) as Record<string, unknown>) : undefined;
    return responder({ path, method, body }, fetchSpy.mock.calls.length);
  });
  vi.stubGlobal("fetch", fetchSpy);
  return fetchSpy;
}

function recordedCalls(fetchSpy: ReturnType<typeof vi.fn>): FetchCall[] {
  return fetchSpy.mock.calls.map(([input, init]) => {
    const requestInit = init as RequestInit | undefined;
    const body =
      typeof requestInit?.body === "string"
        ? (JSON.parse(requestInit.body) as Record<string, unknown>)
        : undefined;
    return { path: String(input), method: requestInit?.method ?? "GET", body };
  });
}

async function flush(): Promise<void> {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

function savingResponder(): (call: FetchCall, index: number) => Response {
  let revision = 0;
  return (call) => {
    const body = call.body ?? {};
    revision += 1;
    return json({
      library_id: "podcasts",
      item_id: "ep1",
      position_seconds: Number(body.position_seconds ?? 0),
      duration_seconds: Number(body.duration_seconds ?? 300),
      revision,
    });
  };
}

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(() => Promise.resolve());
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => undefined);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  Object.defineProperty(document, "visibilityState", { configurable: true, value: "visible" });
});

function mountPlayer(): {
  player: () => ReturnType<typeof usePlayer>;
  audio: HTMLAudioElement;
} {
  let current!: ReturnType<typeof usePlayer>;
  function Probe() {
    current = usePlayer();
    return null;
  }
  const { container } = render(
    <PlayerProvider>
      <Probe />
    </PlayerProvider>,
  );
  return { player: () => current, audio: audioElement(container) };
}

describe("audio progress saving", () => {
  it("saves on pause, quotes the last revision, and skips moves under two seconds", async () => {
    const fetchSpy = stubFetch(savingResponder());
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 30, 300);

    act(() => {
      audio.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    await flush();
    expect(recordedCalls(fetchSpy)[0]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 30, duration_seconds: 300 },
    });

    // Less than two seconds from the last saved position: not a new listening position, so no write.
    setMedia(audio, 31, 300);
    act(() => {
      audio.dispatchEvent(new Event("pause"));
    });
    await flush();
    expect(fetchSpy).toHaveBeenCalledTimes(1);

    setMedia(audio, 35, 300);
    act(() => {
      audio.dispatchEvent(new Event("pause"));
    });
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(2));
    await flush();
    expect(recordedCalls(fetchSpy)[1]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 35, duration_seconds: 300, expected_revision: 1 },
    });
  });

  it("saves deliberate seeks and marks a backward seek explicit_seek", async () => {
    const fetchSpy = stubFetch(savingResponder());
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 0, 300);

    act(() => player().seekTo(120));
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    await flush();
    expect(recordedCalls(fetchSpy)[0]?.body).toEqual({ position_seconds: 120, duration_seconds: 300 });

    act(() => player().skip(-30));
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(2));
    await flush();
    expect(recordedCalls(fetchSpy)[1]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 90, duration_seconds: 300, expected_revision: 1, explicit_seek: true },
    });
  });

  it("saves the finished track on ended and applies the next queue track's own saved position", async () => {
    const fetchSpy = stubFetch(savingResponder());
    const { player, audio } = mountPlayer();
    act(() => player().playQueue([track("ep1", "podcasts", { startAt: 120 }), track("ep2", "podcasts", { startAt: 450 })], 0));
    setMedia(audio, 0, 3600);
    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(120);

    act(() => {
      audio.dispatchEvent(new Event("ended"));
    });
    expect(player().track?.id).toBe("ep2");
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    expect(recordedCalls(fetchSpy)[0]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 3600, duration_seconds: 3600 },
    });

    act(() => {
      audio.dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio.currentTime).toBe(450);
  });

  it("saves the current position on stop", async () => {
    const fetchSpy = stubFetch(savingResponder());
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 75, 300);

    act(() => player().stop());
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    expect(recordedCalls(fetchSpy)[0]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 75, duration_seconds: 300 },
    });
    expect(player().track).toBeUndefined();
  });

  it("flushes on pagehide and when the page becomes hidden", async () => {
    const fetchSpy = stubFetch(savingResponder());
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 44, 300);

    act(() => {
      window.dispatchEvent(new Event("pagehide"));
    });
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    await flush();
    expect(recordedCalls(fetchSpy)[0]?.body).toEqual({ position_seconds: 44, duration_seconds: 300 });

    setMedia(audio, 48, 300);
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(2));
    await flush();
    expect(recordedCalls(fetchSpy)[1]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 48, duration_seconds: 300, expected_revision: 1 },
    });

    Object.defineProperty(document, "visibilityState", { configurable: true, value: "visible" });
    setMedia(audio, 60, 300);
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await flush();
    expect(fetchSpy).toHaveBeenCalledTimes(2);
  });

  it("checkpoints while playing on the throttle and not while paused", async () => {
    vi.useFakeTimers();
    const fetchSpy = stubFetch(savingResponder());
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 25, 300);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(recordedCalls(fetchSpy)[0]?.body).toEqual({ position_seconds: 25, duration_seconds: 300 });

    setMedia(audio, 45, 300);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(fetchSpy).toHaveBeenCalledTimes(2);
    expect(recordedCalls(fetchSpy)[1]?.body).toMatchObject({ position_seconds: 45, duration_seconds: 300 });

    act(() => {
      audio.dispatchEvent(new Event("pause"));
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(fetchSpy).toHaveBeenCalledTimes(2);
  });

  it("re-reads the revision on 409 and retries a backward seek once with explicit_seek", async () => {
    let puts = 0;
    const fetchSpy = stubFetch((call) => {
      if (call.method === "GET") {
        return json({ library_id: "podcasts", item_id: "ep1", position_seconds: 50, duration_seconds: 300, revision: 7 });
      }
      puts += 1;
      if (puts === 1) return new Response("conflict", { status: 409 });
      return json({
        library_id: "podcasts",
        item_id: "ep1",
        position_seconds: Number(call.body?.position_seconds ?? 0),
        duration_seconds: 300,
        revision: 8,
      });
    });
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 100, 300);

    act(() => player().seekTo(20));
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(3));
    await flush();
    const calls = recordedCalls(fetchSpy);
    expect(calls[0]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 20, duration_seconds: 300, explicit_seek: true },
    });
    expect(calls[1]).toEqual({ path: "/api/audio-progress/podcasts/ep1", method: "GET", body: undefined });
    expect(calls[2]).toEqual({
      path: "/api/audio-progress/podcasts/ep1",
      method: "PUT",
      body: { position_seconds: 20, duration_seconds: 300, expected_revision: 7, explicit_seek: true },
    });
    expect(fetchSpy).toHaveBeenCalledTimes(3);
  });

  it("drops a 409 retry when the saved record is gone (404), leaving playback where it is", async () => {
    const fetchSpy = stubFetch((call) => {
      if (call.method === "GET") return new Response("not found", { status: 404 });
      return new Response("conflict", { status: 409 });
    });
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 100, 300);

    act(() => player().seekTo(20));
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(2));
    await flush();
    expect(fetchSpy).toHaveBeenCalledTimes(2);
    expect(player().track?.id).toBe("ep1");
    expect(player().position).toBe(20);
    expect(player().isPlaying).toBe(true);
  });

  it("never lets a failed save interrupt playback", async () => {
    const fetchSpy = stubFetch(() => new Response("broken", { status: 500 }));
    const { player, audio } = mountPlayer();
    act(() => player().play(track("ep1")));
    setMedia(audio, 100, 300);

    act(() => player().seekTo(40));
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    await flush();
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(player().track?.id).toBe("ep1");
    expect(player().position).toBe(40);
    expect(player().isPlaying).toBe(true);
  });
});
