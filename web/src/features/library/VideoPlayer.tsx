// features/library/VideoPlayer.tsx — plays a film or episode in the browser.
//
// Two ways a file reaches a browser here, and the server decides which: `stream_url` means the file is DirectPlay and
// can be handed to <video> as-is; `hls_url` means it needs transcoding, and the server serves an HLS playlist instead.
// The old detail screen only handled the first case and told the reader to use the classic app for everything else —
// which on the dev box was 134 of 136 video items, so it read as "video does not work".
//
// The HLS client is the vendor file this server already ships (lib/hls.ts explains why not an npm dependency). Native
// HLS is tried first, because Safari and iOS have it and there is no reason to fetch 350 kB to do what the browser
// does.
//
// Resume and progress: the position comes in with the item (`progress` on /api/videos), playback starts there, and the
// position is written back on pause, on a slow tick while playing, on unmount and on the tab going away. Writes omit
// `expected_revision` — a plain Put — because this player is not trying to win a conflict resolution race with a
// phone; last writer wins is what the legacy player does too.
//
// Not built here, on purpose: custom player chrome (the mock-ups' seek bar, ±15, subtitle picker), quality selection,
// and subtitles. The native controls cover playing and seeking honestly; the rest is the plan's 2.3 "player" work and
// pretending otherwise would mean a half-working custom bar over a working native one.
import { useEffect, useRef, useState } from "react";
import { Text, Inline, Button } from "../../ui";
import { loadHls, nativeHlsSupport, type HlsInstance } from "../../lib/hls";
import { saveVideoProgress, saveVideoSeek } from "./api/videoProgress";

const PROGRESS_TICK_MS = 15_000;
/** Below this many seconds in, a "resume" is noise — the reader barely started. */
const RESUME_THRESHOLD_S = 5;
/** Within this many seconds of the end, treat it as finished rather than resuming at the credits. */
const RESUME_END_GUARD_S = 10;

export interface VideoPlayerProps {
  libraryId: string;
  itemId: string;
  /** The file's revision, sent with progress so a replaced file cannot inherit a stranger's position. */
  mediaRevision: string;
  /** Direct-play source; absent when the file needs transcoding. */
  streamUrl: string | undefined;
  /** Transcoded HLS playlist; absent when the file plays directly. */
  hlsUrl: string | undefined;
  positionSeconds: number;
  durationSeconds: number;
}

export function VideoPlayer({ libraryId, itemId, mediaRevision, streamUrl, hlsUrl, positionSeconds, durationSeconds }: VideoPlayerProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [error, setError] = useState<string | undefined>(undefined);
  const [ready, setReady] = useState(false);

  const resumeAt =
    positionSeconds > RESUME_THRESHOLD_S && (durationSeconds === 0 || positionSeconds < durationSeconds - RESUME_END_GUARD_S)
      ? positionSeconds
      : 0;

  // Keeping these in a ref means the progress writer never needs to re-run its effect when playback moves.
  const latest = useRef({ position: resumeAt, duration: durationSeconds });
  const reported = useRef(0);

  useEffect(() => {
    const video = videoRef.current;
    if (video === null) return;
    if (streamUrl !== undefined) {
      video.src = streamUrl;
      // `ready` is set from the element's own `canplay` event (below), not here: a setState in an effect body
      // re-renders the tree synchronously on mount for something the browser is about to report anyway.
      return;
    }
    if (hlsUrl === undefined) {
      // No source at all — the detail screen doesn't render this player in that case, and the render below says so
      // without needing state.
      return;
    }

    let hls: HlsInstance | undefined;
    let cancelled = false;

    async function attach() {
      const element = videoRef.current;
      if (element === null) return;
      // hls.js **first**, native second — the opposite order looks safer and is wrong. Chromium answers
      // "maybe" to canPlayType("application/vnd.apple.mpegurl") and then cannot decode the playlist at all, so a
      // native-first check hands it a source that loads metadata and then sits there. MSE (which is what
      // Hls.isSupported() really tests) is the reliable signal; native HLS is the fallback for iOS Safari, which is
      // the platform that genuinely has it.
      try {
        const Hls = await loadHls();
        if (cancelled || videoRef.current === null) return;
        if (Hls.isSupported()) {
          hls = new Hls({
            // The legacy player's numbers, kept: 30 s forward buffer rides out a slow disk without pinning
            // hundreds of megabytes, and the 60 MB cap matters on a phone.
            maxBufferLength: 30,
            backBufferLength: 30,
            maxBufferSize: 60 * 1024 * 1024,
            startPosition: resumeAt > 0 ? resumeAt : -1,
          });
          hls.attachMedia(videoRef.current);
          hls.on(Hls.Events.MEDIA_ATTACHED, () => hls?.loadSource(hlsUrl!));
          hls.on(Hls.Events.MANIFEST_PARSED, () => {
            if (videoRef.current !== null) videoRef.current.currentTime = resumeAt;
            setReady(true);
          });
          hls.on(Hls.Events.ERROR, (_event, data) => {
            if (data.fatal !== true) return;
            // One retry for a network error: a transcode that is still starting looks exactly like one, and it
            // usually succeeds on the second attempt.
            if (data.type === "networkError") {
              hls?.loadSource(hlsUrl!);
              return;
            }
            setError("Playback stopped unexpectedly. Try again, or open this in the classic app.");
          });
          return;
        }
      } catch {
        if (cancelled) return;
      }
      if (nativeHlsSupport(element)) {
        element.src = hlsUrl!;
        return;
      }
      setError("This browser cannot play transcoded video.");
    }

    void attach();
    return () => {
      cancelled = true;
      hls?.destroy();
    };
  }, [streamUrl, hlsUrl, resumeAt]);

  // Resume position for direct-play files, which have no manifest event to wait for.
  useEffect(() => {
    const video = videoRef.current;
    if (video === null || resumeAt === 0) return;
    const onLoaded = () => {
      video.currentTime = resumeAt;
    };
    video.addEventListener("loadedmetadata", onLoaded, { once: true });
    return () => video.removeEventListener("loadedmetadata", onLoaded);
  }, [resumeAt]);

  useEffect(() => {
    const video = videoRef.current;
    if (video === null) return;

    function write(force: boolean) {
      const element = videoRef.current;
      if (element === null || element.currentTime === 0 || !Number.isFinite(element.duration)) return;
      // Don't re-send the same second over and over; a paused element fires `pause` more than once in some browsers.
      if (!force && Math.abs(element.currentTime - reported.current) < 1) return;
      reported.current = element.currentTime;
      const payload = {
        libraryId,
        itemId,
        positionSeconds: element.currentTime,
        durationSeconds: element.duration,
        mediaRevision,
      };
      void saveVideoProgress(payload).catch(async () => {
        // A checkpoint that goes *backwards* is a deliberate seek (rewind, or dragging the bar left), and the server
        // rejects those by design. Retrying as an explicit seek is what makes rewinding stick instead of silently
        // leaving the old position on the server.
        try {
          await saveVideoSeek(payload);
        } catch {
          // Progress is a convenience; a failed save must not interrupt the film.
        }
      });
    }

    const onTime = () => {
      latest.current = { position: video.currentTime, duration: video.duration };
    };
    const onPause = () => write(true);
    const onEnded = () => write(true);
    const tick = window.setInterval(() => {
      if (!video.paused) write(false);
    }, PROGRESS_TICK_MS);
    const onHidden = () => {
      if (document.visibilityState === "hidden") write(true);
    };

    video.addEventListener("timeupdate", onTime);
    video.addEventListener("pause", onPause);
    video.addEventListener("ended", onEnded);
    document.addEventListener("visibilitychange", onHidden);
    return () => {
      window.clearInterval(tick);
      video.removeEventListener("timeupdate", onTime);
      video.removeEventListener("pause", onPause);
      video.removeEventListener("ended", onEnded);
      document.removeEventListener("visibilitychange", onHidden);
      // Leaving the screen is the most reliable moment to save; `pause` does not always fire on unmount.
      write(true);
    };
  }, [libraryId, itemId, mediaRevision]);

  if (streamUrl === undefined && hlsUrl === undefined) {
    return <Text size="13" muted>This file has no playable source.</Text>;
  }

  if (error !== undefined) {
    return (
      <Inline gap={8} align="center">
        <Text size="13" tone="error">{error}</Text>
        <Button variant="secondary" onClick={() => window.location.reload()}>Reload</Button>
      </Inline>
    );
  }

  return (
    <div style={{ width: "100%" }}>
      <video
        ref={videoRef}
        controls
        playsInline
        preload="metadata"
        onCanPlay={() => setReady(true)}
        style={{ width: "100%", borderRadius: "var(--radius-12)", background: "#000" }}
      />
      {!ready && <Text size="11" muted>Opening…</Text>}
      {hlsUrl !== undefined && ready && (
        <Text size="11" muted>Playing a transcoded stream. It may take a moment to start and to seek.</Text>
      )}
    </div>
  );
}
