// features/library/VideoPlayback.tsx — the full-screen player itself: the video element, the chrome over it, HLS
// attach, audio/subtitle switching and progress. A feature component rather than a screen, because it owns layout
// (law L2: screens compose primitives, features may own CSS).
//
// The chrome imitates no mock-up, because there is no player sheet — Kevin's reference was Plex ("i prefer a bit more
// plex styled video playback compared to seeing embedded video on the web browser like that"), which is what this is:
// the film owns the screen, the controls fade away while watching, and they come back on any movement or tap.
//
// Behaviour worth knowing:
//   * controls hide after a few seconds **while playing** and never while paused; any pointer movement, tap or key
//     wakes them (a paused player that hides its controls strands the reader);
//   * the seek bar is a real <input type=range> drawn behind a painted track, so dragging, keyboard and screen readers
//     all work without a custom gesture;
//   * `timeupdate` is ignored while the reader is dragging, or the thumb fights the playhead;
//   * keyboard: space/k play-pause, ←/→ ±15 s, f fullscreen, Escape back;
//   * an audio track is a different playlist URL (the server's stream carries the audio index), so switching re-attaches
//     at the current playhead;
//   * subtitles are WebVTT <track> elements, and only tracks the probe marked `text` are offered — image-based PGS
//     cannot be converted, so listing them would be offering a control that always fails.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { IconButton, Inline, Menu, Text } from "../../ui";
// Imported directly, not through ui/index: the barrel is shared by every screen, so re-exporting the player's
// primitives there would pull Radix Dialog and the player chrome into the entry chunk and undo the route split.
import { CaptionOverlay } from "../../ui/CaptionOverlay";
import { PlaybackSettingsSheet } from "../../ui/PlaybackSettingsSheet";
import { VideoPlayerSurface } from "../../ui/VideoPlayerSurface";
import { useActiveCues } from "./useActiveCues";
import { loadHls, nativeHlsSupport, type HlsInstance } from "../../lib/hls";
import { hlsRetries } from "../../lib/hlsRetries";
import {
  cueStyle,
  loadSubtitlePreferences,
  saveSubtitlePreferences,
  type SubtitlePreferences,
} from "../../lib/subtitlePreferences";
import { fetchVideoProgress, saveVideoProgress, saveVideoSeek } from "./api/videoProgress";
import { subtitleTrackUrl } from "./api/subtitles";
import { saveTrackPreference, type TrackPreferenceKind } from "./api/videoPreferences";
import {
  registerVideoPreferenceWrite,
  useOptionalQueryClient,
} from "../../lib/videoPreferenceRefresh";
import { HttpError } from "../../lib/http";
import type { MediaTrack, VideoVersion } from "./api/mediaDetail";
import { ImageCaptions } from "./ImageCaptions";
import { audioMenuItems, subtitleMenuItems, trackLabel } from "./trackLabels";
import { isJellyfinServerLibrary } from "./kinds";
import { useSubtitleWindows } from "./useSubtitleWindows";
import { useVideoSession } from "../player/PlayerContext";

/** iOS Safari exposes video fullscreen only on the element (the native player), never on the shell. */
type WebKitFullscreenVideo = HTMLVideoElement & {
  webkitEnterFullscreen?: () => void;
  webkitExitFullscreen?: () => void;
  /** Older WebKit spelling; still present on some embedded iOS web views. */
  webkitRequestFullScreen?: () => void;
  webkitDisplayingFullscreen?: boolean;
};

const PROGRESS_TICK_MS = 15_000;
const CONTROLS_IDLE_MS = 3_000;
const SEEK_STEP_S = 15;
const RESUME_THRESHOLD_S = 5;
const RESUME_END_GUARD_S = 10;
const PLAY_BLOCKED_HINT = "This browser blocked playback. Tap play again.";
/** A recovered stream must advance this far before another automatic recovery is allowed. */
const RECOVERY_ADVANCE_S = 0.25;
const VIDEO_MEDIA_SESSION_ACTIONS: readonly MediaSessionAction[] = [
  "play",
  "pause",
  "seekbackward",
  "seekforward",
  "seekto",
  "nexttrack",
  "previoustrack",
];

/** navigator.mediaSession is absent on some browsers, and jsdom has none at all. */
function videoMediaSession(): MediaSession | undefined {
  if (typeof navigator === "undefined") return undefined;
  return navigator.mediaSession ?? undefined;
}

function createVideoMediaMetadata(title: string): MediaMetadata | null {
  const Ctor = globalThis.MediaMetadata;
  if (typeof Ctor !== "function") return null;
  try {
    return new Ctor({ title });
  } catch {
    return null;
  }
}

function setVideoMediaSessionHandler(
  session: MediaSession,
  action: MediaSessionAction,
  handler: MediaSessionActionHandler | null,
): void {
  try {
    session.setActionHandler(action, handler);
  } catch {
    /* not every browser has every action */
  }
}

/** Only NotAllowedError means the browser's autoplay policy refused the play; AbortError/NotSupportedError happen
 *  while the stream is attaching or a load interrupts a pending play, and the next tap or the ready stream handles them. */
function isNotAllowedError(reason: unknown): boolean {
  return (
    typeof reason === "object" &&
    reason !== null &&
    (reason as { name?: unknown }).name === "NotAllowedError"
  );
}

/** Append `?source=<mediaSourceId>` (or `&source=` when the URL already has a query), URL-encoded. */
function withSource(url: string, sourceId: string | undefined): string {
  if (sourceId === undefined || sourceId === "") return url;
  const separator = url.includes("?") ? "&" : "?";
  return `${url}${separator}source=${encodeURIComponent(sourceId)}`;
}

function hlsUrlFor(libraryId: string, itemId: string, audioIndex: number, sourceId?: string): string {
  return withSource(
    `/api/video-hls/${encodeURIComponent(libraryId)}/${encodeURIComponent(itemId)}/${audioIndex}/index.m3u8`,
    sourceId,
  );
}

export interface VideoPlaybackProps {
  libraryId: string;
  itemId: string;
  title: string;
  mediaRevision: string;
  streamUrl: string | undefined;
  hlsUrl: string | undefined;
  /** Chosen Jellyfin MediaSource id; absent keeps the server's default source. */
  sourceId?: string | undefined;
  /** True while the detail props still belong to the previous version (route changed, new answer in flight). */
  detailPending?: boolean | undefined;
  /** Selectable versions (present on multi-source Jellyfin items); enables mid-play switching. */
  versions?: VideoVersion[] | undefined;
  positionSeconds: number;
  /** The raw saved position on the server, when `positionSeconds` is a deliberate restart at 0. */
  serverPositionSeconds?: number | undefined;
  durationSeconds: number;
  audioTracks: MediaTrack[];
  subtitleTracks: MediaTrack[];
  /** Server-resolved starting tracks for this account and version. */
  defaultAudioIndex?: number | undefined;
  defaultSubtitleIndex?: number | undefined;
  /** Show/film key used when a user pick is remembered; falls back to itemId. */
  preferenceKey?: string | undefined;
  /** Chosen on the detail screen before Play (route `?audio=`); ignored unless it names a real audio track. */
  initialAudioIndex?: number | undefined;
  /** Chosen on the detail screen before Play (route `?subtitle=`); ignored unless it names a real subtitle track. */
  initialSubtitleIndex?: number | undefined;
  /** Explicit `?subtitle=off`: subtitles off even when the server resolved a subtitle default. */
  initialSubtitleOff?: boolean | undefined;
  /** Record mid-play choices in the route so a reload keeps them; absent leaves the route alone. */
  onAudioTrackChange?: ((index: number) => void) | undefined;
  onSubtitleTrackChange?: ((index: number | undefined) => void) | undefined;
  onVersionChange?: ((sourceId: string) => void) | undefined;
  onBack: () => void;
  onOpenDetail: () => void;
}

export function VideoPlayback({
  libraryId,
  itemId,
  title,
  mediaRevision,
  streamUrl,
  hlsUrl,
  sourceId,
  detailPending,
  versions,
  positionSeconds,
  serverPositionSeconds,
  durationSeconds,
  audioTracks,
  subtitleTracks,
  defaultAudioIndex,
  defaultSubtitleIndex,
  preferenceKey,
  initialAudioIndex,
  initialSubtitleIndex,
  initialSubtitleOff,
  onAudioTrackChange,
  onSubtitleTrackChange,
  onVersionChange,
  onBack,
  onOpenDetail,
}: VideoPlaybackProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const shellRef = useRef<HTMLDivElement>(null);
  const queryClient = useOptionalQueryClient();

  const [playing, setPlaying] = useState(false);
  const [ready, setReady] = useState(false);
  /** The native iOS player or picture-in-picture owns the picture: the page overlay cannot draw there. */
  const [nativePresentation, setNativePresentation] = useState(false);
  /** A non-fatal browser autoplay block: shown over the live player, cleared by the next successful play/attempt. */
  const [playBlocked, setPlayBlocked] = useState(false);
  const [error, setError] = useState<string | undefined>(undefined);
  const [position, setPosition] = useState(positionSeconds);
  const [duration, setDuration] = useState(durationSeconds);
  const [buffered, setBuffered] = useState(0);
  const [controlsVisible, setControlsVisible] = useState(true);
  const [fullscreen, setFullscreen] = useState(false);
  /** While the reader drags the bar, `timeupdate` must not fight the thumb. */
  const [scrubbing, setScrubbing] = useState(false);

  /** Subtitle appearance and speed are per-device preferences (lib/subtitlePreferences), read once and applied live. */
  const [preferences, setPreferences] = useState<SubtitlePreferences>(() => loadSubtitlePreferences());
  const [settingsOpen, setSettingsOpen] = useState(false);

  // The route's `?source=` is the starting version. When a caller supplies `onVersionChange` the route
  // owns the target version and the new detail answer arrives with it; without that callback (standalone
  // player) the requested version is kept locally.
  const [pendingSwitch, setPendingSwitch] = useState<{ from: string | undefined; to: string } | undefined>(undefined);
  const pendingApplies =
    onVersionChange === undefined && pendingSwitch !== undefined && pendingSwitch.from === sourceId;
  const versionTarget = pendingApplies ? pendingSwitch.to : sourceId;
  // Props may still belong to the previous version until the route catches up and the detail answer is no
  // longer a placeholder; nothing attaches or derives tracks from a mismatched answer before then.
  const detailReady = detailPending !== true;
  const activeSourceId = detailReady ? versionTarget : undefined;
  const selectedSourceId = versionTarget ?? activeSourceId;
  const versionKey = `${itemId}\u0000${versionTarget ?? ""}`;

  const defaultAudio = audioTracks.find((track) => track.default === true) ?? audioTracks[0];
  const serverAudioIndex =
    defaultAudioIndex !== undefined && audioTracks.some((track) => track.index === defaultAudioIndex)
      ? defaultAudioIndex
      : undefined;
  const serverSubtitleIndex =
    defaultSubtitleIndex !== undefined && subtitleTracks.some((track) => track.index === defaultSubtitleIndex)
      ? defaultSubtitleIndex
      : undefined;
  // A pre-play pick from the detail screen wins only when it still names a track this item carries; anything
  // else (absent, malformed or stale) keeps the server-resolved track, then the file defaults. An explicit
  // `subtitle=off` must win over a stored subtitle default.
  const requestedAudio =
    initialAudioIndex !== undefined && audioTracks.some((track) => track.index === initialAudioIndex)
      ? initialAudioIndex
      : undefined;
  const requestedSubtitle =
    initialSubtitleOff === true
      ? undefined
      : initialSubtitleIndex !== undefined && subtitleTracks.some((track) => track.index === initialSubtitleIndex)
        ? initialSubtitleIndex
        : undefined;
  const fallbackAudioIndex = requestedAudio ?? serverAudioIndex ?? defaultAudio?.index;
  const fallbackSubtitleIndex =
    initialSubtitleOff === true ? undefined : (requestedSubtitle ?? serverSubtitleIndex);
  // A user's own pick is tagged with the version it was made on. Switching version changes the key, so the
  // new version's server-resolved tracks apply without an effect resetting them; a same-version detail
  // refetch keeps the key and therefore never overwrites the pick.
  const [audioPick, setAudioPick] = useState<{ version: string; index: number } | undefined>(undefined);
  const [subtitlePick, setSubtitlePick] = useState<{ version: string; index: number | undefined } | undefined>(undefined);
  const pickedAudio =
    audioPick !== undefined &&
    audioPick.version === versionKey &&
    audioTracks.some((track) => track.index === audioPick.index)
      ? audioPick.index
      : undefined;
  const audioIndex = pickedAudio ?? fallbackAudioIndex;
  const subtitleIndex =
    subtitlePick !== undefined && subtitlePick.version === versionKey
      ? subtitlePick.index !== undefined &&
        subtitleTracks.some((track) => track.index === subtitlePick.index)
        ? subtitlePick.index
        : undefined
      : fallbackSubtitleIndex;
  const chosenSubtitle = subtitleTracks.find((track) => track.index === subtitleIndex);
  const chosenSubtitleIsText = chosenSubtitle?.text === true;
  const chosenSubtitleIndex = chosenSubtitle?.index;
  // Retry count and load status belong to the current version/track selection: a new version or track starts
  // clean without an effect resetting them.
  const [subtitleReload, setSubtitleReload] = useState<{ version: string; key: number }>({
    version: versionKey,
    key: 0,
  });
  const subtitleReloadKey = subtitleReload.version === versionKey ? subtitleReload.key : 0;
  const setSubtitleReloadKey = useCallback(
    (next: number | ((key: number) => number)) => {
      setSubtitleReload((current) => {
        const base = current.version === versionKey ? current.key : 0;
        return { version: versionKey, key: typeof next === "function" ? next(base) : next };
      });
    },
    [versionKey],
  );
  const subtitleStatusKey = `${versionKey}\u0000${subtitleIndex ?? "off"}\u0000${subtitleReloadKey}`;
  const [subtitleStatusState, setSubtitleStatusState] = useState<
    { key: string; status: "idle" | "loading" | "error" } | undefined
  >(undefined);
  const subtitleFallbackStatus: "idle" | "loading" | "error" =
    subtitleIndex !== undefined &&
    subtitleTracks.some((track) => track.index === subtitleIndex && track.text === true)
      ? "loading"
      : "idle";
  const subtitleStatus =
    subtitleStatusState !== undefined && subtitleStatusState.key === subtitleStatusKey
      ? subtitleStatusState.status
      : subtitleFallbackStatus;
  const setSubtitleStatus = useCallback(
    (status: "idle" | "loading" | "error") => {
      setSubtitleStatusState({ key: subtitleStatusKey, status });
    },
    [subtitleStatusKey],
  );

  /** Saves a user's explicit track pick (including Off) for this show/film. Failure never disturbs playback. */
  const rememberTrackPick = useCallback(
    (kind: TrackPreferenceKind, value: number | "off") => {
      let language = "off";
      if (value !== "off") {
        const track = (kind === "audio" ? audioTracks : subtitleTracks).find((entry) => entry.index === value);
        if (track === undefined) return;
        language = track.language?.trim() || track.title?.trim() || "";
        if (language === "") return;
      }
      registerVideoPreferenceWrite(
        queryClient,
        saveTrackPreference(libraryId, preferenceKey ?? itemId, kind, language),
      ).catch(() => {
        // A pick is a convenience; a failed save must not interrupt the film.
      });
    },
    [libraryId, itemId, preferenceKey, audioTracks, subtitleTracks, queryClient],
  );
  const nativePresentationRef = useRef(false);
  const updateNativePresentation = useCallback((active: boolean) => {
    nativePresentationRef.current = active;
    setNativePresentation(active);
  }, []);
  // A remote file's subtitle cannot be extracted whole; its text tracks are loaded window by window around the
  // playhead and added to the same TextTrack, so both the overlay and native fullscreen keep working.
  const windowedSubtitles = isJellyfinServerLibrary(libraryId);
  const windowController = useSubtitleWindows({
    enabled: detailReady && windowedSubtitles && chosenSubtitleIsText && chosenSubtitleIndex !== undefined,
    libraryId,
    itemId,
    trackIndex: chosenSubtitleIndex,
    sourceId: activeSourceId,
    position,
    duration,
    videoRef,
  });
  const effectiveSubtitleStatus =
    windowedSubtitles && chosenSubtitleIsText ? windowController.status : subtitleStatus;
  // Where to land after a track switch. Held as an object so the play state survives too — changing the audio track
  // must not silently pause a film the person was watching.
  //
  // It is read and cleared by the *source* effect body, never by that effect's cleanup. Cleanup runs first on every
  // dependency change, so clearing it there wiped the position before the new stream could read it and every track
  // switch restarted the film from the beginning, which is exactly what Kevin reported.
  const switchAt = useRef<{ at: number; playing: boolean } | undefined>(undefined);

  const openAt =
    positionSeconds > RESUME_THRESHOLD_S && (durationSeconds === 0 || positionSeconds < durationSeconds - RESUME_END_GUARD_S)
      ? positionSeconds
      : 0;
  // The position to open at is captured once. `positionSeconds` is live: it is the saved progress, and this
  // player writes progress every few seconds, so a refetch of the detail query hands back a new value. Reading
  // the prop directly put it in the source effect's dependencies, and every such change tore the stream down
  // and re-attached at the saved position — mid-film, without resuming. The screen does not mount this
  // component until the detail has loaded, so the first value is the real one.
  const openAtRef = useRef(openAt);
  // `reported` is where playback actually starts (openAt, not the raw saved position — a film near its end or
  // under the resume threshold starts at 0), so an early forward checkpoint is never mistaken for a rewind.
  const reported = useRef(openAt);
  // A session that starts at 0 (explicit "From the start", finished/near-end reopen, or under the resume threshold)
  // writes its first checkpoints behind the stored server position; those are deliberate restarts, not stale devices.
  const startedFromZero = useRef(openAt === 0);
  // The server position this tab last knew (the raw loaded progress, then each confirmed checkpoint/seek). A 409 is
  // only ours to retry as an explicit seek when the server still holds that position.
  const lastServerPosition = useRef(serverPositionSeconds ?? positionSeconds);
  const writeSequence = useRef(0);
  const confirmedSequence = useRef(0);
  /** Invalidates an older play() rejection after a newer tap or a 'playing' event. */
  const playAttempt = useRef(0);
  /** Invalidates a media error from a source that was replaced or removed. */
  const sourceToken = useRef(0);
  /** Where to resume when the error view retries a stream that failed mid-play. */
  const resumeAt = useRef<number | undefined>(undefined);
  /** An ordinary open (or a track switch that was playing) waiting for its position before starting. */
  const pendingStart = useRef<{ wanted: boolean } | undefined>(undefined);
  /** Set false on unmount so a pending orientation lock can release instead of leaking. */
  const orientationActive = useRef(true);
  /** The last known playhead; kept when a media error resets the element's own currentTime to 0. */
  const lastPositionRef = useRef(openAt);
  /** Whether the person was playing (not merely loading): a recovery resumes only if this was true. */
  const playingRef = useRef(false);
  /** Playback has really started for the current attach; an error before that never auto-recovers. */
  const playbackStartedRef = useRef(false);
  /** One automatic recovery is allowed, re-armed only after playback advances past the recovered point. */
  const recoveryArmedRef = useRef(true);
  const recoveryFloorRef = useRef(0);
  /** Final failure shown over the player; cleared by a retry/recovery attach. */
  const failedRef = useRef(false);
  /** Which source path attached the element, for deciding whether a press on play has a usable source. */
  const sourceModeRef = useRef<"direct" | "hls" | "native" | undefined>(undefined);
  /** Stops the currently attached source (listeners, timers, hls.js instance, pending async). */
  const stopSourceRef = useRef<(() => void) | undefined>(undefined);
  /** The latest attachSource callback, so a media error can reload the same source at once. */
  const attachSourceRef = useRef<(startAt: number, shouldPlay: boolean, immediatePlay?: boolean) => void>(() => {});
  const sourceKeyRef = useRef<string | undefined>(undefined);
  /** Latest chrome actions read by the lock-screen handlers registered once per playing/title change. */
  const mediaActionsRef = useRef<{
    togglePlay: () => void;
    seekBy: (delta: number) => void;
    seekTo: (seconds: number) => void;
    needsRecovery: (video: HTMLVideoElement) => boolean;
  }>({
    togglePlay: () => {},
    seekBy: () => {},
    seekTo: () => {},
    needsRecovery: () => false,
  });

  // The audio player yields the media session to the video while this player is open: pause it, save its
  // position and release its lock-screen handlers. Closing the player gives the handlers back, still paused.
  const videoSession = useVideoSession();
  useEffect(() => {
    const release = videoSession.claim();
    return () => release();
  }, [videoSession]);

  // A phone held upright shows a 16:9 film in a letterbox two-thirds the height of the screen. Plex rotates; so
  // does this, where the platform allows it — locked when fullscreen opens and released when it closes, never on
  // an ordinary tap elsewhere in the player.
  const lockedOrientation = useRef(false);
  /** Set on the iOS native player path; it rotates itself, so the orientation lock must not run. */
  const nativeFullscreen = useRef(false);
  const unlockOrientation = useCallback(() => {
    if (!lockedOrientation.current) return;
    lockedOrientation.current = false;
    const orientation = window.screen.orientation as ScreenOrientation & { unlock?: () => void };
    try {
      orientation?.unlock?.();
    } catch {
      // Nothing to do: the browser will restore its own orientation on the next rotation.
    }
  }, []);
  const lockOrientation = useCallback(() => {
    const orientation = window.screen.orientation as ScreenOrientation & { lock?: (mode: string) => Promise<void> };
    if (!orientationActive.current || nativeFullscreen.current || lockedOrientation.current) return;
    if (typeof orientation?.lock !== "function") return;
    lockedOrientation.current = true;
    try {
      void Promise.resolve(orientation.lock("landscape")).then(
        () => {
          if (orientationActive.current) return;
          lockedOrientation.current = false;
          try {
            orientation.unlock?.();
          } catch {
            // Already left the player; the browser restores orientation itself.
          }
        },
        () => {
          // Refused (not fullscreen, or unsupported): portrait playback stays letterboxed, which is fine.
          if (orientationActive.current) lockedOrientation.current = false;
        },
      );
    } catch {
      lockedOrientation.current = false;
    }
  }, []);
  useEffect(() => {
    orientationActive.current = true;
    return () => {
      orientationActive.current = false;
      unlockOrientation();
    };
  }, [unlockOrientation]);

  // Direct play carries the file's own default audio. When another track is wanted (or picked) and the server
  // has a converted stream, use HLS for that track instead; without a converted stream keep direct play.
  const directAudioIndex = defaultAudio?.index;
  const convertDirectAudio =
    streamUrl !== undefined &&
    hlsUrl !== undefined &&
    audioIndex !== undefined &&
    directAudioIndex !== undefined &&
    audioIndex !== directAudioIndex;
  const playlist = useMemo(() => {
    if (!detailReady) return undefined;
    if (streamUrl !== undefined && !convertDirectAudio) return undefined;
    if (audioIndex !== undefined) return hlsUrlFor(libraryId, itemId, audioIndex, activeSourceId);
    return hlsUrl === undefined ? undefined : withSource(hlsUrl, activeSourceId);
  }, [detailReady, streamUrl, convertDirectAudio, hlsUrl, libraryId, itemId, audioIndex, activeSourceId]);
  const directUrl =
    !detailReady || streamUrl === undefined || convertDirectAudio
      ? undefined
      : withSource(streamUrl, activeSourceId);

  // Tell the server when this HLS stream is abandoned (unmount or audio switch)
  // so a Jellyfin transcode stops immediately instead of waiting for idle expiry.
  // sendBeacon is POST, which the stop route accepts because it survives unload.
  useEffect(() => {
    if (playlist === undefined) return;
    const target = playlist;
    return () => {
      if (typeof navigator !== "undefined" && typeof navigator.sendBeacon === "function") {
        navigator.sendBeacon(target);
      }
    };
  }, [playlist]);

  // ---- source -------------------------------------------------------------------------------------------------
  /** Start or resume playback; only a NotAllowedError is worth the "tap again" hint. */
  const requestPlay = useCallback((video: HTMLVideoElement) => {
    const attempt = playAttempt.current + 1;
    playAttempt.current = attempt;
    const result = video.play() as Promise<void> | undefined;
    // Some embedded webviews do not return the standard promise; there is no rejection to handle then.
    if (result === undefined || typeof result.then !== "function") return;
    void result.then(
      () => {
        if (playAttempt.current === attempt) setPlayBlocked(false);
      },
      (reason: unknown) => {
        if (playAttempt.current !== attempt) return;
        // AbortError/NotSupportedError (and anything else) are transient while the source attaches or reloads:
        // silent. Only an autoplay refusal merits the tapping-play-again hint, and never the fatal error screen.
        if (isNotAllowedError(reason)) setPlayBlocked(true);
      },
    );
  }, []);

  const stopActiveSource = useCallback(() => {
    sourceToken.current += 1;
    const stop = stopSourceRef.current;
    stopSourceRef.current = undefined;
    stop?.();
  }, []);

  const attachSource = useCallback(
    (startAt: number, shouldPlay: boolean, immediatePlay = false) => {
      stopActiveSource();
      const video = videoRef.current;
      if (video === null) return;
      const token = sourceToken.current;
      let cancelled = false;
      let failing = false;
      let playIssued = false;
      setReady(false);
      setError(undefined);
      setPlayBlocked(false);
      failedRef.current = false;
      lastPositionRef.current = startAt;
      const isStale = () => cancelled || sourceToken.current !== token;
      /** Track an automatic start waiting for its stream's start position; a pause before then cancels it. */
      const pending = shouldPlay ? { wanted: true } : undefined;
      pendingStart.current = pending;
      const consumeStart = (current: { wanted: boolean } | undefined) => {
        if (pendingStart.current === current) pendingStart.current = undefined;
        return current?.wanted === true;
      };
      const keptPosition = (element: HTMLVideoElement | null): number => {
        const current = element !== null && Number.isFinite(element.currentTime) ? element.currentTime : 0;
        if (current > 0) return current;
        return lastPositionRef.current > 0 ? lastPositionRef.current : Math.max(0, current);
      };
      const leaveNativeFullscreenOnFailure = () => {
        if (!nativeFullscreen.current) return;
        const element = videoRef.current as WebKitFullscreenVideo | null;
        nativeFullscreen.current = false;
        updateNativePresentation(false);
        setFullscreen(false);
        unlockOrientation();
        if (element !== null && typeof element.webkitExitFullscreen === "function") {
          try {
            element.webkitExitFullscreen();
          } catch {
            // The native player owns the screen; the state above still restores the message and Retry.
          }
        }
      };
      const showFinalError = (element: HTMLVideoElement | null) => {
        if (isStale() || failing) return;
        failing = true;
        failedRef.current = true;
        const kept = keptPosition(element);
        resumeAt.current = kept;
        lastPositionRef.current = kept;
        playingRef.current = false;
        // A fatal media error does not set the element's paused state; pause explicitly so the failed element
        // never looks like it is still playing to a play request.
        element?.pause();
        setPlaying(false);
        setError("Playback stopped. Try again.");
        leaveNativeFullscreenOnFailure();
      };
      const handleMediaFailure = (element: HTMLVideoElement | null) => {
        if (isStale() || failing) return;
        const kept = keptPosition(element);
        lastPositionRef.current = kept;
        resumeAt.current = kept;
        if (playbackStartedRef.current && recoveryArmedRef.current) {
          // One automatic reload of the same source at the kept position. A failure before playback really
          // advances again lands on the error overlay instead of starting another request loop.
          recoveryArmedRef.current = false;
          recoveryFloorRef.current = kept;
          playbackStartedRef.current = false;
          const wasPlaying = playingRef.current;
          attachSourceRef.current(kept, wasPlaying);
          return;
        }
        showFinalError(element);
      };
      const watchMediaErrors = (target: HTMLVideoElement, requireSrc = true) => {
        const onError = () => {
          if (isStale()) return;
          if (requireSrc) {
            const src = target.getAttribute("src");
            if (src === null || src === "") return;
          }
          handleMediaFailure(target);
        };
        target.addEventListener("error", onError);
        return () => target.removeEventListener("error", onError);
      };

      if (directUrl !== undefined) {
        // DirectPlay has no playlist to parse, so the resume/switch position has to be applied when the element
        // reports its metadata. Without this the film started at 0 while the detail button said "Resume from…".
        sourceModeRef.current = "direct";
        let started = false;
        let detachMeta: (() => void) | undefined;
        const detachMediaError = watchMediaErrors(video);
        const applyStart = () => {
          if (isStale() || started) return;
          started = true;
          video.currentTime = startAt;
          lastPositionRef.current = startAt;
          setPosition(startAt);
          const wanted = consumeStart(pending);
          if (wanted && !playIssued) {
            playIssued = true;
            requestPlay(video);
          }
        };
        const apply = () => {
          applyStart();
          detachMeta?.();
          detachMeta = undefined;
        };
        detachMeta = () => video.removeEventListener("loadedmetadata", apply);
        video.addEventListener("loadedmetadata", apply);
        video.src = directUrl;
        if (video.readyState >= 1) apply();
        if (immediatePlay && !playIssued) {
          playIssued = true;
          requestPlay(video);
        }
        stopSourceRef.current = () => {
          cancelled = true;
          if (pendingStart.current === pending) pendingStart.current = undefined;
          detachMediaError();
          detachMeta?.();
          video.removeEventListener("loadedmetadata", apply);
        };
        return;
      }
      if (playlist === undefined) {
        sourceModeRef.current = undefined;
        stopSourceRef.current = () => {
          cancelled = true;
          if (pendingStart.current === pending) pendingStart.current = undefined;
        };
        return;
      }

      // Consumed once, here: a re-run for any other reason (a progress prop, a remount) must fall back to openAt
      // rather than seek back to a stale switch position.
      const playlistUrl = playlist;
      let started = false;
      let hls: HlsInstance | undefined;
      let retryTimer: number | undefined;
      let pendingReload: { at: number; shouldStart: boolean } | undefined;
      let detachMeta: (() => void) | undefined;
      let detachMediaError: (() => void) | undefined;
      const retries = hlsRetries();
      stopSourceRef.current = () => {
        cancelled = true;
        if (pendingStart.current === pending) pendingStart.current = undefined;
        if (retryTimer !== undefined) window.clearTimeout(retryTimer);
        detachMeta?.();
        detachMediaError?.();
        const instance = hls;
        hls = undefined;
        instance?.destroy();
      };

      async function attach() {
        const target = videoRef.current;
        if (target === null) return;
        // hls.js **first**, native second — the opposite order looks safer and is wrong: Chromium answers "maybe" to
        // canPlayType("application/vnd.apple.mpegurl") and then cannot decode the playlist at all.
        try {
          const Hls = await loadHls();
          if (isStale() || videoRef.current === null) return;
          if (Hls.isSupported()) {
            sourceModeRef.current = "hls";
            detachMediaError = watchMediaErrors(target, false);
            hls = new Hls({
              maxBufferLength: 30,
              backBufferLength: 30,
              maxBufferSize: 60 * 1024 * 1024,
              startPosition: startAt > 0 ? startAt : -1,
            });
            hls.attachMedia(target);
            hls.on(Hls.Events.MEDIA_ATTACHED, () => {
              if (!isStale()) hls?.loadSource(playlistUrl);
            });
            hls.on(Hls.Events.MANIFEST_PARSED, () => {
              if (isStale()) return;
              const reload = pendingReload;
              if (reload !== undefined) {
                pendingReload = undefined;
                target.currentTime = reload.at;
                lastPositionRef.current = reload.at;
                setPosition(reload.at);
                if (pendingStart.current === pending) pendingStart.current = undefined;
                if (reload.shouldStart) requestPlay(target);
                return;
              }
              if (started) return;
              started = true;
              target.currentTime = startAt;
              lastPositionRef.current = startAt;
              setPosition(startAt);
              // An ordinary open starts playing as soon as its start position is applied; a switch keeps what the
              // person was doing (playing stays playing, paused stays paused).
              if (consumeStart(pending)) requestPlay(target);
            });
            hls.on(Hls.Events.FRAG_LOADED, () => retries.healthy());
            hls.on(Hls.Events.ERROR, (_event, data) => {
              if (isStale()) return;
              if (data.fatal !== true) return;
              const at = keptPosition(target);
              const wasPlaying = playingRef.current || pendingStart.current?.wanted === true;
              pendingReload = { at, shouldStart: wasPlaying };
              if (data.type === "networkError" && recoveryArmedRef.current && !playbackStartedRef.current) {
                // Bounded: a manifest 404, an offline client or an expired session fails again the instant it is
                // retried, so reloading without a limit is a request loop against our own server that never
                // reaches the error message. The bound is on *consecutive* failures — a fragment that arrived
                // clears it, or three transient blips would spend the allowance for the rest of the film.
                const delay = retries.fail();
                if (delay === undefined) {
                  pendingReload = undefined;
                  showFinalError(target);
                  return;
                }
                if (retryTimer === undefined) {
                  retryTimer = window.setTimeout(() => {
                    retryTimer = undefined;
                    if (isStale()) return;
                    hls?.loadSource(playlistUrl);
                  }, delay);
                }
                return;
              }
              pendingReload = undefined;
              handleMediaFailure(target);
            });
            return;
          }
        } catch {
          if (isStale()) return;
        }
        if (nativeHlsSupport(target)) {
          // Mirror DirectPlay: setting currentTime before metadata is ignored or throws on iOS, so wait for the
          // element's first loadedmetadata. A track/version switch in flight resumes once that position is applied.
          sourceModeRef.current = "native";
          detachMediaError = watchMediaErrors(target);
          const applyStart = () => {
            if (isStale() || started) return;
            started = true;
            target.currentTime = startAt;
            lastPositionRef.current = startAt;
            setPosition(startAt);
            const wanted = consumeStart(pending);
            if (wanted && !playIssued) {
              playIssued = true;
              requestPlay(target);
            }
          };
          const apply = () => {
            applyStart();
            detachMeta?.();
            detachMeta = undefined;
          };
          detachMeta = () => target.removeEventListener("loadedmetadata", apply);
          target.addEventListener("loadedmetadata", apply);
          target.src = playlistUrl;
          if (target.readyState >= 1) apply();
          if (immediatePlay && !playIssued) {
            playIssued = true;
            requestPlay(target);
          }
          return;
        }
        failedRef.current = true;
        setError("This browser cannot play transcoded video.");
      }

      void attach();
    },
    [directUrl, playlist, requestPlay, stopActiveSource, unlockOrientation, updateNativePresentation],
  );

  useEffect(() => {
    attachSourceRef.current = attachSource;
  }, [attachSource]);

  const sourceKey = `${directUrl ?? ""}\u0000${playlist ?? ""}`;
  useEffect(() => {
    if (sourceKeyRef.current !== sourceKey) {
      sourceKeyRef.current = sourceKey;
      playbackStartedRef.current = false;
      recoveryArmedRef.current = true;
      recoveryFloorRef.current = 0;
      resumeAt.current = undefined;
      failedRef.current = false;
    }
    // While the route/version is switching, the props may still be the previous version's: never attach a
    // source built from mismatched item tracks or request the old version's index against the new source.
    if (!detailReady) return;
    if (directUrl === undefined && playlist === undefined) {
      stopActiveSource();
      return;
    }
    const carry = switchAt.current;
    switchAt.current = undefined;
    const retryAt = resumeAt.current;
    resumeAt.current = undefined;
    const startAt = carry?.at ?? retryAt ?? openAtRef.current;
    // An ordinary open and a retry both start playing; a source switch keeps what the person was doing.
    const shouldStart = carry === undefined ? true : carry.playing;
    attachSource(startAt, shouldStart);
    return () => stopActiveSource();
  }, [detailReady, directUrl, playlist, sourceKey, attachSource, stopActiveSource]);

  // ---- media events drive the chrome --------------------------------------------------------------------------
  useEffect(() => {
    const video = videoRef.current;
    if (video === null) return;
    const onTime = () => {
      if (Number.isFinite(video.currentTime)) {
        lastPositionRef.current = video.currentTime;
        if (
          playbackStartedRef.current &&
          !recoveryArmedRef.current &&
          video.currentTime > recoveryFloorRef.current + RECOVERY_ADVANCE_S
        ) {
          recoveryArmedRef.current = true;
        }
      }
      if (!scrubbing) setPosition(video.currentTime);
      if (Number.isFinite(video.duration)) setDuration(video.duration);
      const ranges = video.buffered;
      if (ranges.length > 0) setBuffered(ranges.end(ranges.length - 1));
    };
    const onPlay = () => {
      playingRef.current = true;
      playbackStartedRef.current = true;
      setPlaying(true);
    };
    const onPlaying = () => {
      playAttempt.current += 1;
      playingRef.current = true;
      playbackStartedRef.current = true;
      setPlaying(true);
      setReady(true);
      setPlayBlocked(false);
    };
    const onPause = () => {
      // Pausing before the stream is ready must cancel the automatic start waiting for its position.
      if (pendingStart.current !== undefined) pendingStart.current.wanted = false;
      playingRef.current = false;
      setPlaying(false);
    };
    const onCanPlay = () => setReady(true);
    const onLoadedData = () => setReady(true);
    const onMeta = () => {
      if (Number.isFinite(video.duration)) setDuration(video.duration);
    };
    video.addEventListener("timeupdate", onTime);
    video.addEventListener("progress", onTime);
    video.addEventListener("play", onPlay);
    video.addEventListener("playing", onPlaying);
    video.addEventListener("pause", onPause);
    video.addEventListener("canplay", onCanPlay);
    video.addEventListener("loadeddata", onLoadedData);
    video.addEventListener("loadedmetadata", onMeta);
    return () => {
      video.removeEventListener("timeupdate", onTime);
      video.removeEventListener("progress", onTime);
      video.removeEventListener("play", onPlay);
      video.removeEventListener("playing", onPlaying);
      video.removeEventListener("pause", onPause);
      video.removeEventListener("canplay", onCanPlay);
      video.removeEventListener("loadeddata", onLoadedData);
      video.removeEventListener("loadedmetadata", onMeta);
    };
  }, [scrubbing]);

  // ---- progress -----------------------------------------------------------------------------------------------
  useEffect(() => {
    const video = videoRef.current;
    if (video === null) return;

    function write(force: boolean, keepalive = false) {
      // `video`, not `videoRef.current`: React detaches refs before it runs this effect's cleanup, so on unmount
      // the ref is already null and the final save silently did nothing — the last few seconds of the film were
      // lost every time someone left the player.
      const element = video;
      if (element === null || element.currentTime === 0 || !Number.isFinite(element.duration)) return;
      if (!force && Math.abs(element.currentTime - reported.current) < 1) return;
      const position = element.currentTime;
      // A checkpoint is a deliberate rewind when this player itself moved backwards since its last confirmed
      // position, or when playback began at 0 (restart/finished replay) and is still behind the stored server
      // position. A 409 caused by another device advancing the same film is not a local seek, and retrying it as an
      // explicit seek would overwrite that newer position.
      const movedBackwards =
        position + 0.25 < reported.current ||
        (startedFromZero.current && position + 0.25 < lastServerPosition.current);
      const payload = {
        libraryId,
        itemId,
        positionSeconds: position,
        durationSeconds: element.duration,
        mediaRevision,
      };
      const sequence = writeSequence.current + 1;
      writeSequence.current = sequence;
      const confirm = () => {
        if (sequence <= confirmedSequence.current) return;
        confirmedSequence.current = sequence;
        reported.current = position;
        lastServerPosition.current = position;
      };
      void (async () => {
        try {
          if (keepalive) await saveVideoProgress(payload, { keepalive: true });
          else await saveVideoProgress(payload);
          confirm();
          return;
        } catch (error) {
          if (!(error instanceof HttpError) || error.status !== 409 || !movedBackwards) return;
          try {
            // The checkpoint was refused. Only a rewind against the same server state this tab last confirmed may
            // become an explicit seek; if another device moved the server record, keep that newer position.
            const current = await fetchVideoProgress(libraryId, itemId);
            if (Math.abs(current.position_seconds - lastServerPosition.current) > 0.25) return;
            await saveVideoSeek(payload, current.revision ?? 0);
            confirm();
          } catch {
            // Progress is a convenience; a failed save must not interrupt the film.
          }
        }
      })();
    }

    const onPause = () => write(true);
    const onEnded = () => write(true);
    const tick = window.setInterval(() => {
      if (!video.paused) write(false);
    }, PROGRESS_TICK_MS);
    const onHidden = () => {
      if (document.visibilityState === "hidden") write(true, true);
    };

    video.addEventListener("pause", onPause);
    video.addEventListener("ended", onEnded);
    document.addEventListener("visibilitychange", onHidden);
    window.addEventListener("pagehide", onHidden);
    return () => {
      window.clearInterval(tick);
      video.removeEventListener("pause", onPause);
      video.removeEventListener("ended", onEnded);
      document.removeEventListener("visibilitychange", onHidden);
      window.removeEventListener("pagehide", onHidden);
      write(true, true);
    };
  }, [libraryId, itemId, mediaRevision]);

  // ---- preferences --------------------------------------------------------------------------------------------
  // Speed applies to the element directly (it survives a source switch because it is element state, not playlist
  // state), and everything is written back so the next film opens with the same look and pace.
  useEffect(() => {
    const video = videoRef.current;
    if (video !== null) video.playbackRate = preferences.speed;
    saveSubtitlePreferences(preferences);
  }, [preferences, ready]);

  // ---- subtitles ----------------------------------------------------------------------------------------------
  // The one owner of every text track's mode. In the page it stays "hidden" so useActiveCues draws the lines itself;
  // only the native iOS player and picture-in-picture need the browser's own renderer, where "showing" draws the
  // chosen track and the page overlay is hidden. Deriving the mode from state on every run means a ready change, a
  // track switch, a source recovery or a remounted track can never undo the native choice.
  useEffect(() => {
    const video = videoRef.current;
    if (video === null) return;
    const tracks = video.textTracks;
    if (tracks === undefined || tracks === null) return;
    const hasChosenText = subtitleIndex !== undefined &&
      subtitleTracks.some((track) => track.index === subtitleIndex && track.text === true);
    for (let i = 0; i < tracks.length; i += 1) {
      const track = tracks[i];
      if (track === undefined) continue;
      const index = track.id === "" ? Number.NaN : Number(track.id);
      if (!Number.isFinite(index) || index !== subtitleIndex || !hasChosenText) {
        if (track.mode !== "disabled") track.mode = "disabled";
        continue;
      }
      const wanted = nativePresentation ? "showing" : "hidden";
      if (track.mode !== wanted) track.mode = wanted;
    }
  }, [subtitleIndex, subtitleTracks, ready, nativePresentation, subtitleReloadKey, activeSourceId]);

  // Loading and failure state for the chosen text track: the browser's track element owns the fetch, so its load and
  // error events (plus readyState on mount) are the truth. Image tracks keep their own manifest handling.
  useEffect(() => {
    if (!chosenSubtitleIsText || chosenSubtitleIndex === undefined || windowedSubtitles) return;
    const video = videoRef.current;
    if (video === null) return;
    const element = video.querySelector<HTMLTrackElement>(`track[id="${chosenSubtitleIndex}"]`);
    if (element === null) return;
    let cancelled = false;
    const setIfCurrent = (next: "idle" | "error") => {
      if (!cancelled) setSubtitleStatus(next);
    };
    const onLoad = () => setIfCurrent("idle");
    const onError = () => setIfCurrent("error");
    const tracks = video.textTracks;
    let textTrack: TextTrack | undefined;
    if (tracks !== undefined && tracks !== null) {
      for (let i = 0; i < tracks.length; i += 1) {
        if (tracks[i]?.id === String(chosenSubtitleIndex)) textTrack = tracks[i];
      }
    }
    const readyState = (element as HTMLTrackElement & { readyState?: number }).readyState;
    if (readyState === 2) queueMicrotask(() => setIfCurrent("idle"));
    else if (readyState === 3) queueMicrotask(() => setIfCurrent("error"));
    element.addEventListener("load", onLoad);
    element.addEventListener("error", onError);
    textTrack?.addEventListener("load", onLoad);
    textTrack?.addEventListener("error", onError);
    textTrack?.addEventListener("cuechange", onLoad);
    return () => {
      cancelled = true;
      element.removeEventListener("load", onLoad);
      element.removeEventListener("error", onError);
      textTrack?.removeEventListener("load", onLoad);
      textTrack?.removeEventListener("error", onError);
      textTrack?.removeEventListener("cuechange", onLoad);
    };
  }, [chosenSubtitleIndex, chosenSubtitleIsText, windowedSubtitles, subtitleReloadKey, activeSourceId, subtitleStatusKey, setSubtitleStatus]);

  // Adopt whatever the native player's own subtitle menu left showing when we return to the page.
  const adoptNativeSubtitleChoice = useCallback(() => {
    const video = videoRef.current;
    if (video === null) return;
    const tracks = video.textTracks;
    if (tracks === undefined || tracks === null) return;
    const showing: number[] = [];
    for (let i = 0; i < tracks.length; i += 1) {
      const track = tracks[i];
      if (track === undefined || track.mode !== "showing" || track.id === "") continue;
      const parsed = Number(track.id);
      if (Number.isFinite(parsed)) showing.push(parsed);
    }
    const current = subtitleIndex;
    const currentIsText = current !== undefined &&
      subtitleTracks.some((track) => track.index === current && track.text === true);
    if (showing.length === 0) {
      if (currentIsText) {
        setSubtitlePick({ version: versionKey, index: undefined });
        setSubtitleReloadKey(0);
        setSubtitleStatus("idle");
        rememberTrackPick("subtitle", "off");
        onSubtitleTrackChange?.(undefined);
      }
      return;
    }
    let next = showing[0];
    if (current !== undefined && showing.includes(current)) {
      next = showing.find((index) => index !== current) ?? current;
    }
    if (next !== undefined && next !== current) {
      setSubtitlePick({ version: versionKey, index: next });
      setSubtitleReloadKey(0);
      setSubtitleStatus("loading");
      rememberTrackPick("subtitle", next);
      onSubtitleTrackChange?.(next);
    }
  }, [
    subtitleIndex,
    subtitleTracks,
    onSubtitleTrackChange,
    rememberTrackPick,
    versionKey,
    setSubtitleReloadKey,
    setSubtitleStatus,
  ]);

  // ---- chrome auto-hide ---------------------------------------------------------------------------------------
  /** One idle timer for the initial hide and every wake: two timers let a wake at 2.5 s still hide at 3 s. */
  const idleTimer = useRef<number | undefined>(undefined);
  /** Open menus/tooltips/settings/focus holds that keep the chrome visible regardless of the idle timer. */
  const controlsHoldCount = useRef(0);
  const armIdle = useCallback(() => {
    window.clearTimeout(idleTimer.current);
    idleTimer.current = undefined;
    if (controlsHoldCount.current > 0) return;
    idleTimer.current = window.setTimeout(() => {
      idleTimer.current = undefined;
      if (controlsHoldCount.current > 0) return;
      const video = videoRef.current;
      if (video !== null && !video.paused) setControlsVisible(false);
    }, CONTROLS_IDLE_MS);
  }, []);
  const wake = useCallback(() => {
    setControlsVisible(true);
    armIdle();
  }, [armIdle]);
  const acquireHold = useCallback(() => {
    controlsHoldCount.current += 1;
    window.clearTimeout(idleTimer.current);
    idleTimer.current = undefined;
    setControlsVisible(true);
  }, []);
  const releaseHold = useCallback(() => {
    controlsHoldCount.current = Math.max(0, controlsHoldCount.current - 1);
    if (controlsHoldCount.current === 0) armIdle();
  }, [armIdle]);

  // Arm the one timer on mount; the controls hide after it unless a hold or a pause keeps them.
  useEffect(() => {
    armIdle();
    return () => {
      window.clearTimeout(idleTimer.current);
      idleTimer.current = undefined;
    };
  }, [armIdle]);

  /** Open player menus: also suppresses the video tap that dismisses a menu so it does not toggle playback. */
  const openMenuPanels = useRef(0);
  const reportMenuPanel = useCallback(
    (open: boolean) => {
      const before = openMenuPanels.current;
      openMenuPanels.current = Math.max(0, before + (open ? 1 : -1));
      if (before === 0 && openMenuPanels.current > 0) acquireHold();
      else if (before > 0 && openMenuPanels.current === 0) releaseHold();
    },
    [acquireHold, releaseHold],
  );
  const openMenuTooltips = useRef(0);
  const reportMenuTooltip = useCallback(
    (open: boolean) => {
      const before = openMenuTooltips.current;
      openMenuTooltips.current = Math.max(0, before + (open ? 1 : -1));
      if (before === 0 && openMenuTooltips.current > 0) acquireHold();
      else if (before > 0 && openMenuTooltips.current === 0) releaseHold();
    },
    [acquireHold, releaseHold],
  );
  /** Set by a video pointer press while a menu is open, consumed by the click that follows the dismissal. */
  const suppressVideoClick = useRef(false);

  // Keyboard focus inside the controls holds them open; focus gained by a pointer does not, so clicking a
  // transport button still lets the chrome fade again after the idle delay.
  const keyboardInput = useRef(true);
  useEffect(() => {
    const shell = shellRef.current;
    if (shell === null) return undefined;
    let focusHeld = false;
    const setFocusHeld = (next: boolean) => {
      if (focusHeld === next) return;
      focusHeld = next;
      if (next) acquireHold();
      else releaseHold();
    };
    const onFocusIn = (event: FocusEvent) => {
      const target = event.target;
      if (target instanceof Node && shell.contains(target)) setFocusHeld(keyboardInput.current);
    };
    const onFocusOut = (event: FocusEvent) => {
      const next = event.relatedTarget;
      if (next instanceof Node && shell.contains(next)) return;
      setFocusHeld(false);
    };
    const onPointerDown = () => {
      keyboardInput.current = false;
      if (focusHeld) setFocusHeld(false);
    };
    const onKeyDown = () => {
      keyboardInput.current = true;
    };
    shell.addEventListener("focusin", onFocusIn);
    shell.addEventListener("focusout", onFocusOut);
    window.addEventListener("pointerdown", onPointerDown, true);
    window.addEventListener("keydown", onKeyDown, true);
    return () => {
      shell.removeEventListener("focusin", onFocusIn);
      shell.removeEventListener("focusout", onFocusOut);
      window.removeEventListener("pointerdown", onPointerDown, true);
      window.removeEventListener("keydown", onKeyDown, true);
      if (focusHeld) releaseHold();
    };
  }, [acquireHold, releaseHold]);

  // The settings sheet is a Radix dialog whose focus trap leaves the player, so its open state is its hold token
  // and closing it starts the three seconds again.
  const settingsHeld = useRef(false);
  const setSettingsHeld = useCallback(
    (held: boolean) => {
      if (settingsHeld.current === held) return;
      settingsHeld.current = held;
      if (held) acquireHold();
      else releaseHold();
    },
    [acquireHold, releaseHold],
  );

  function elementNeedsRecovery(video: HTMLVideoElement): boolean {
    if (failedRef.current) return true;
    if (video.error !== null && video.error !== undefined) return true;
    if (directUrl === undefined && playlist === undefined) return true;
    const mode = sourceModeRef.current;
    if (mode === "direct" || mode === "native") {
      const src = video.getAttribute("src");
      if (src === null || src === "") return true;
    }
    return false;
  }

  /** Reload the same source inside the user's press, at the kept position, and start playing. */
  function recoverOnPress() {
    const video = videoRef.current;
    if (video === null) return;
    if (directUrl === undefined && playlist === undefined) {
      failedRef.current = true;
      setPlaying(false);
      setError("Playback stopped. Try again.");
      return;
    }
    const current = Number.isFinite(video.currentTime) && video.currentTime > 0 ? video.currentTime : 0;
    const kept = resumeAt.current ?? (current > 0 ? current : lastPositionRef.current);
    resumeAt.current = undefined;
    switchAt.current = undefined;
    recoveryArmedRef.current = false;
    recoveryFloorRef.current = kept;
    playbackStartedRef.current = false;
    setPlaying(false);
    attachSourceRef.current(kept, true, true);
  }

  function retryPlayback() {
    const video = videoRef.current;
    if (video === null) return;
    const current = Number.isFinite(video.currentTime) && video.currentTime > 0 ? video.currentTime : 0;
    const kept = resumeAt.current ?? (current > 0 ? current : lastPositionRef.current);
    resumeAt.current = undefined;
    switchAt.current = undefined;
    recoveryArmedRef.current = false;
    recoveryFloorRef.current = kept;
    playbackStartedRef.current = false;
    setPlaying(false);
    attachSourceRef.current(kept, true);
  }

  function togglePlay() {
    const video = videoRef.current;
    if (video === null) return;
    // Another tap dismisses the hint; if this play is blocked again the rejection shows it again.
    setPlayBlocked(false);
    if (elementNeedsRecovery(video)) {
      recoverOnPress();
      wake();
      return;
    }
    if (video.paused) requestPlay(video);
    else video.pause();
    wake();
  }

  function seekBy(delta: number) {
    const video = videoRef.current;
    if (video === null) return;
    const limit = Number.isFinite(video.duration) ? video.duration : video.currentTime + delta;
    video.currentTime = Math.min(Math.max(0, video.currentTime + delta), limit);
    lastPositionRef.current = video.currentTime;
    setPosition(video.currentTime);
    wake();
  }

  function seekTo(seconds: number) {
    const video = videoRef.current;
    if (video === null) return;
    video.currentTime = seconds;
    lastPositionRef.current = seconds;
    setPosition(seconds);
  }

  const toggleFullscreen = useCallback(async () => {
    const video = videoRef.current as WebKitFullscreenVideo | null;
    // The native iOS player is exiting through its own API, not the document's.
    if (nativeFullscreen.current) {
      if (video !== null && typeof video.webkitExitFullscreen === "function") {
        try {
          video.webkitExitFullscreen();
        } catch {
          // The native player owns the screen; if it refuses, the end event still syncs the state.
        }
      }
      return;
    }
    // iOS Safari has no unprefixed Fullscreen API at all: fullscreenElement and exitFullscreen are absent,
    // not null, so only treat this as "on" when an element is actually held and the exit method exists.
    if (document.fullscreenElement && typeof document.exitFullscreen === "function") {
      try {
        await document.exitFullscreen();
      } catch {
        // Leaving fullscreen is the browser's call; nothing more to do here.
      }
      unlockOrientation();
      return;
    }
    // Android and desktop: element fullscreen (plus the orientation lock inside this gesture).
    const shell = shellRef.current;
    if (document.fullscreenEnabled && typeof shell?.requestFullscreen === "function") {
      try {
        await shell.requestFullscreen();
        lockOrientation();
        return;
      } catch {
        // Refused: fall through to the video element's own fullscreen if it offers one.
      }
    }
    // iOS Safari/PWA: Element fullscreen is unimplemented, so the native video player is the only fullscreen.
    // It rotates landscape video itself, so no screen.orientation.lock here.
    if (video === null) return;
    try {
      if (typeof video.webkitEnterFullscreen === "function") {
        nativeFullscreen.current = true;
        video.webkitEnterFullscreen();
      } else if (typeof video.webkitRequestFullScreen === "function") {
        nativeFullscreen.current = true;
        video.webkitRequestFullScreen();
      }
    } catch {
      nativeFullscreen.current = false;
      // A browser that refuses fullscreen simply stays windowed; playback is unaffected.
    }
  }, [lockOrientation, unlockOrientation]);

  useEffect(() => {
    const onChange = () => {
      const active = Boolean(document.fullscreenElement);
      setFullscreen(active);
      if (!active) unlockOrientation();
    };
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, [unlockOrientation]);

  // The native iOS video player does not touch document.fullscreenElement; its own events drive the button state and
  // the track mode (only the video element is on screen there, so our page overlay cannot draw).
  useEffect(() => {
    const video = videoRef.current as WebKitFullscreenVideo | null;
    if (video === null) return;
    const onBegin = () => {
      nativeFullscreen.current = true;
      updateNativePresentation(true);
      setFullscreen(true);
    };
    const onEnd = () => {
      if (nativePresentationRef.current) adoptNativeSubtitleChoice();
      nativeFullscreen.current = false;
      updateNativePresentation(false);
      setFullscreen(false);
      unlockOrientation();
    };
    video.addEventListener("webkitbeginfullscreen", onBegin);
    video.addEventListener("webkitendfullscreen", onEnd);
    return () => {
      video.removeEventListener("webkitbeginfullscreen", onBegin);
      video.removeEventListener("webkitendfullscreen", onEnd);
    };
  }, [adoptNativeSubtitleChoice, unlockOrientation, updateNativePresentation]);

  // Picture-in-picture shows the video element alone too, so the same rule applies while it is active.
  useEffect(() => {
    const video = videoRef.current as (WebKitFullscreenVideo & { webkitPresentationMode?: string }) | null;
    if (video === null) return;
    const onEnter = () => updateNativePresentation(true);
    const onLeave = () => {
      if (nativePresentationRef.current) adoptNativeSubtitleChoice();
      updateNativePresentation(false);
    };
    const onPresentationMode = () => {
      if (video.webkitPresentationMode === "picture-in-picture") updateNativePresentation(true);
      else onLeave();
    };
    video.addEventListener("enterpictureinpicture", onEnter);
    video.addEventListener("leavepictureinpicture", onLeave);
    video.addEventListener("webkitpresentationmodechanged", onPresentationMode);
    return () => {
      video.removeEventListener("enterpictureinpicture", onEnter);
      video.removeEventListener("leavepictureinpicture", onLeave);
      video.removeEventListener("webkitpresentationmodechanged", onPresentationMode);
    };
  }, [adoptNativeSubtitleChoice, updateNativePresentation]);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      const video = videoRef.current;
      if (video === null) return;
      // The settings sheet owns the keyboard while it is open: Escape must close the panel, not walk out of the film,
      // and space must not pause the video while a button in the panel has focus.
      if (settingsOpen) return;
      if (event.key === " " || event.key === "k") {
        event.preventDefault();
        togglePlay();
      } else if (event.key === "ArrowRight") {
        event.preventDefault();
        seekBy(SEEK_STEP_S);
      } else if (event.key === "ArrowLeft") {
        event.preventDefault();
        seekBy(-SEEK_STEP_S);
      } else if (event.key === "f") {
        void toggleFullscreen();
      } else if (event.key === "Escape" && !document.fullscreenElement && !nativeFullscreen.current) {
        onBack();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  useEffect(() => {
    mediaActionsRef.current = { togglePlay, seekBy, seekTo, needsRecovery: elementNeedsRecovery };
  });

  // While the video is open the media session belongs to it: its title, play/pause and seeking, never the paused
  // audio track. The PlayerProvider releases its own handlers when this player claims the session and restores them
  // on close, still paused.
  useEffect(() => {
    const session = videoMediaSession();
    if (session === undefined) return;
    const metadata = createVideoMediaMetadata(title);
    if (metadata !== null) session.metadata = metadata;
    session.playbackState = playing ? "playing" : "paused";
    setVideoMediaSessionHandler(session, "play", () => {
      const video = videoRef.current;
      if (video === null) return;
      // A failed element may still report paused=false after a fatal error; a play request must recover it
      // rather than being silently ignored.
      if (video.paused || mediaActionsRef.current.needsRecovery(video)) {
        mediaActionsRef.current.togglePlay();
      }
    });
    setVideoMediaSessionHandler(session, "pause", () => {
      videoRef.current?.pause();
    });
    setVideoMediaSessionHandler(session, "seekbackward", (details) => {
      const offset =
        typeof details?.seekOffset === "number" && Number.isFinite(details.seekOffset)
          ? details.seekOffset
          : SEEK_STEP_S;
      mediaActionsRef.current.seekBy(-offset);
    });
    setVideoMediaSessionHandler(session, "seekforward", (details) => {
      const offset =
        typeof details?.seekOffset === "number" && Number.isFinite(details.seekOffset)
          ? details.seekOffset
          : SEEK_STEP_S;
      mediaActionsRef.current.seekBy(offset);
    });
    setVideoMediaSessionHandler(session, "seekto", (details) => {
      const seekTime = details?.seekTime;
      if (typeof seekTime === "number" && Number.isFinite(seekTime)) {
        mediaActionsRef.current.seekTo(Math.max(0, seekTime));
      }
    });
    setVideoMediaSessionHandler(session, "nexttrack", null);
    setVideoMediaSessionHandler(session, "previoustrack", null);
    return () => {
      for (const action of VIDEO_MEDIA_SESSION_ACTIONS) {
        setVideoMediaSessionHandler(session, action, null);
      }
      if (session.metadata !== null) session.metadata = null;
    };
  }, [title, playing]);

  function switchAudio(index: number) {
    const canSwitch = audioTracks.length > 1 && (streamUrl === undefined || hlsUrl !== undefined);
    if (index === audioIndex || !canSwitch) return;
    const video = videoRef.current;
    const at = video !== null && video.currentTime > 0 ? video.currentTime : openAt;
    const playing = video !== null && (!video.paused || pendingStart.current?.wanted === true);
    switchAt.current = { at, playing };
    setReady(false);
    setPlayBlocked(false);
    setError(undefined);
    setAudioPick({ version: versionKey, index });
    rememberTrackPick("audio", index);
    onAudioTrackChange?.(index);
  }

  function switchSubtitle(id: string) {
    const next = id === "off" ? undefined : Number(id);
    setSubtitlePick({ version: versionKey, index: next });
    setSubtitleReloadKey(0);
    const nextTrack = subtitleTracks.find((track) => track.index === next);
    setSubtitleStatus(nextTrack?.text === true ? "loading" : "idle");
    rememberTrackPick("subtitle", next === undefined ? "off" : next);
    onSubtitleTrackChange?.(next);
  }

  function retrySubtitle() {
    if (windowedSubtitles && chosenSubtitleIsText) {
      windowController.retry();
      return;
    }
    setSubtitleStatus("loading");
    setSubtitleReloadKey((key) => key + 1);
  }

  // Mid-play version switch: a different MediaSource is a fresh playlist, so
  // re-attach at the current playhead exactly like an audio-track switch.
  function switchSource(next: string) {
    if (next === versionTarget) return;
    const video = videoRef.current;
    const at = video !== null && video.currentTime > 0 ? video.currentTime : openAt;
    const playing = video !== null && (!video.paused || pendingStart.current?.wanted === true);
    switchAt.current = { at, playing };
    setReady(false);
    setPlayBlocked(false);
    setError(undefined);
    if (chosenSubtitleIsText) setSubtitleStatus("loading");
    if (onVersionChange === undefined) setPendingSwitch({ from: sourceId, to: next });
    onVersionChange?.(next);
  }

  // Text tracks become <track> elements and are drawn by CaptionOverlay. Image tracks (PGS — what a 1080p remux
  // actually ships) cannot be WebVTT at all: the server renders them to cue PNGs and ImageCaptions draws those.
  const imageSubtitleIndex = chosenSubtitle !== undefined && chosenSubtitle.text !== true ? chosenSubtitle.index : undefined;
  const playableSubtitles = detailReady ? subtitleTracks.filter((track) => track.text === true) : [];
  const captionLines = useActiveCues(
    subtitleIndex,
    windowedSubtitles ? `window:${windowController.cueVersion}` : subtitleReloadKey,
  );
  const bufferedPercent = duration > 0 ? (buffered / duration) * 100 : 0;
  const subtitleNotice =
    chosenSubtitleIsText && effectiveSubtitleStatus === "loading" ? (
      <span>Loading subtitles</span>
    ) : chosenSubtitleIsText && effectiveSubtitleStatus === "error" ? (
      <>
        <span>Subtitles could not be loaded</span>
        <IconButton
          icon="retry"
          label="Retry subtitles"
          variant="plain"
          size="inline"
          compact
          onClick={retrySubtitle}
        />
      </>
    ) : undefined;

  return (
    <VideoPlayerSurface
      containerRef={shellRef}
      title={title}
      ready={ready}
      notice={playBlocked ? PLAY_BLOCKED_HINT : undefined}
      subtitleNotice={subtitleNotice}
      playing={playing}
      controlsVisible={controlsVisible}
      fullscreen={fullscreen}
      position={position}
      duration={duration}
      bufferedPercent={bufferedPercent}
      error={
        error === undefined ? undefined : (
          <>
            <Text size="14" tone="error">{error}</Text>
            <Inline gap={8}>
              <IconButton icon="retry" label="Retry" variant="primary" onClick={retryPlayback} />
              <IconButton icon="back" label="Back to the film" variant="filled" onClick={onOpenDetail} />
            </Inline>
          </>
        )
      }
      onBack={onBack}
      onTogglePlay={togglePlay}
      onSeekBy={seekBy}
      onSeekTo={seekTo}
      onSeekStart={() => setScrubbing(true)}
      onSeekEnd={() => setScrubbing(false)}
      onToggleFullscreen={() => void toggleFullscreen()}
      onOpenSettings={() => {
        setSettingsHeld(true);
        setSettingsOpen(true);
      }}
      onWake={wake}
      cueVars={cueStyle(preferences)}
      captions={
        nativePresentation ? (
          imageSubtitleIndex === undefined ? undefined : (
            <ImageCaptions
              libraryId={libraryId as string}
              itemId={itemId}
              streamIndex={imageSubtitleIndex}
              position={position}
            />
          )
        ) : (
          <>
            <CaptionOverlay lines={captionLines} lifted={controlsVisible} style={cueStyle(preferences)} />
            {imageSubtitleIndex !== undefined && (
              <ImageCaptions
                libraryId={libraryId as string}
                itemId={itemId}
                streamIndex={imageSubtitleIndex}
                position={position}
              />
            )}
          </>
        )
      }
      menus={
        <>
          {versions !== undefined && versions.length > 1 && (
            <Menu
              label="Version"
              icon="version"
              items={versions.map((version) => ({ id: version.id, label: version.label }))}
              activeIds={selectedSourceId === undefined ? [] : [selectedSourceId]}
              onSelect={switchSource}
              onOpenChange={reportMenuPanel}
              onTooltipOpenChange={reportMenuTooltip}
            />
          )}
          {audioTracks.length > 1 && (streamUrl === undefined || hlsUrl !== undefined) && (
            <Menu
              label="Audio track"
              icon="audioTrack"
              items={audioMenuItems(audioTracks)}
              activeIds={audioIndex === undefined ? [] : [String(audioIndex)]}
              onSelect={(id) => switchAudio(Number(id))}
              onOpenChange={reportMenuPanel}
              onTooltipOpenChange={reportMenuTooltip}
            />
          )}
          {subtitleTracks.length > 0 && (
            <Menu
              label="Subtitles"
              icon="subtitles"
              items={subtitleMenuItems(subtitleTracks)}
              activeIds={[subtitleIndex === undefined ? "off" : String(subtitleIndex)]}
              onSelect={switchSubtitle}
              onOpenChange={reportMenuPanel}
              onTooltipOpenChange={reportMenuTooltip}
            />
          )}
        </>
      }
      video={
        <video
          ref={videoRef}
          playsInline
          preload="metadata"
          onPointerDown={() => {
            suppressVideoClick.current = openMenuPanels.current > 0;
          }}
          onMouseDown={() => {
            suppressVideoClick.current = openMenuPanels.current > 0;
          }}
          onClick={() => {
            if (suppressVideoClick.current) {
              suppressVideoClick.current = false;
              return;
            }
            if (controlsVisible) togglePlay();
            else wake();
          }}
          onDoubleClick={() => seekBy(SEEK_STEP_S)}
        >
          {playableSubtitles.map((track) => {
            const retry = !windowedSubtitles && track.index === subtitleIndex ? subtitleReloadKey : 0;
            return (
              <track
                key={windowedSubtitles ? String(track.index) : `${track.index}:${retry}`}
                id={String(track.index)}
                kind="subtitles"
                src={
                  windowedSubtitles
                    ? undefined
                    : subtitleTrackUrl(libraryId, itemId, track.index, activeSourceId, retry)
                }
                srcLang={track.language === undefined || track.language === "" ? "und" : track.language}
                label={trackLabel(track, `Track ${track.index}`)}
              />
            );
          })}
        </video>
      }
      overlay={
        <PlaybackSettingsSheet
          open={settingsOpen}
          onOpenChange={(open) => {
            setSettingsHeld(open);
            setSettingsOpen(open);
          }}
          preferences={preferences}
          onChange={(patch) => setPreferences((previous) => ({ ...previous, ...patch }))}
          hasSubtitles={playableSubtitles.length > 0}
        />
      }
    />
  );
}
