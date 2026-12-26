// features/player/PlayerContext.tsx — the one `<audio>` element in the whole app (plan §5.6: shell slots, not
// per-screen state). It is mounted once, above the router, so playback survives navigating away from the track
// that started it — the mini player (MiniPlayer.tsx) is the shell's `player` slot, and AudioDetailScreen is the
// "Now Playing" screen the mockup calls the big player; both read this context instead of owning an element.
//
// Scope, honestly: this plays what `/api/audio` already streams (music/podcasts/audiobooks — `stream_url` is
// unconditional there, unlike video's DirectPlay gating). There is still no scrubbing by drag (the progress bar is
// display-only). Positions are remembered server-side via `/api/audio-progress/<library>/<id>`, matching the video
// player's revision and explicit-seek conventions.
//
// **Queue**: a track list handed in by an album/series/episode-list can now advance by itself. It lives here rather
// than in a screen because playback outlives the screen that started it — the whole point of one element above the
// router. Deliberately client-side: the server's `/api/audio-queue` store only accepts *music* libraries
// (internal/web/audio_collection_http.go rejects anything else with 400), so syncing a podcast or audiobook queue
// through it is not possible today, and a queue that worked for only one kind would be worse than one that works
// for all of them in this browser.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { HttpError } from "../../lib/http";
import {
  fetchAudioProgress,
  saveAudioProgress,
  type AudioProgress,
  type AudioProgressWrite,
} from "../library/api/audioProgress";

export interface NowPlayingTrack {
  id: string;
  libraryId: string;
  title: string;
  subtitle: string;
  coverUrl: string;
  formatLabel?: string | undefined;
  streamUrl: string;
  /** Seconds to start from — a saved position from "Continue listening" or an audio shelf item. Applied once the
      stream reports its length, and ignored in the last few seconds, where seeking would only finish the track
      again. */
  startAt?: number | undefined;
}

export interface PlayerState {
  track: NowPlayingTrack | undefined;
  isPlaying: boolean;
  /** Seconds. */
  position: number;
  duration: number;
  play: (track: NowPlayingTrack) => void;
  /** Replaces the queue and starts at `startIndex` (an album's "Play all", a series' first book). */
  playQueue: (tracks: NowPlayingTrack[], startIndex?: number) => void;
  /** Appends one track to the queue without changing what is playing. */
  enqueue: (track: NowPlayingTrack) => void;
  /** The tracks after the current one, for a queue view. */
  queue: NowPlayingTrack[];
  togglePlay: () => void;
  /** Relative seek, clamped to [0, duration] — the mock-up's -15/+15 buttons. */
  skip: (deltaSeconds: number) => void;
  /** Absolute seek, clamped the same way. An audiobook chapter is a position, not an offset from here. */
  seekTo: (seconds: number) => void;
  /** Move within the queue. Both are no-ops without a queue, and both are honest about it through hasNext/hasPrevious. */
  next: () => void;
  previous: () => void;
  hasNext: boolean;
  hasPrevious: boolean;
  /** 0–1. The element's own volume — there is no server-side volume, and none is needed. */
  volume: number;
  setVolume: (value: number) => void;
  stop: () => void;
}

/** The calls that start playback. Their identities never change, so a screen that only hands tracks to the player
    (a shelf, an album, Discover) reads this and is not re-rendered by playback itself. */
export type PlayerActions = Pick<PlayerState, "play" | "playQueue" | "enqueue">;

/** Only what a card needs to know that it is the current track: nothing that changes on `timeupdate`. */
export interface PlayingTrackIdentity {
  id: string;
  libraryId: string;
}

export interface NowPlayingStatus {
  track: PlayingTrackIdentity | undefined;
  isPlaying: boolean;
  togglePlay: () => void;
}

/** The audio player's media-session claim used by an open video player. */
export interface VideoSession {
  /** Pause audio, save its position and release its lock-screen handlers; returns a release for the player close. */
  claim: () => () => void;
}

const PlayerContext = createContext<PlayerState | undefined>(undefined);
const PlayerActionsContext = createContext<PlayerActions | undefined>(undefined);
const NowPlayingStatusContext = createContext<NowPlayingStatus | undefined>(undefined);
const VideoSessionContext = createContext<VideoSession | undefined>(undefined);
const NO_VIDEO_SESSION: VideoSession = { claim: () => () => {} };

// Rows and cards are rendered in isolation by tests and the gallery, without the provider. With no player there is
// simply nothing playing, so the badge stays absent instead of throwing from a primitive.
const IDLE_NOW_PLAYING: NowPlayingStatus = {
  track: undefined,
  isPlaying: false,
  togglePlay: () => {},
};

/** A saved position closer than this to the end starts the track from the top instead: seeking there would only
    end it again a moment later. */
const RESUME_TAIL_SECONDS = 10;

/** Progress checkpoints closer than this to what was last saved are skipped: pausing or seeking a fraction of a
    second after a checkpoint is the same position, not new listening. */
const SAVE_MIN_DELTA_SECONDS = 2;

/** While playing, checkpoint often enough that a lost tab or crash costs only a few seconds. */
const PROGRESS_CHECKPOINT_MS = 10_000;

/** The distance the in-app skip buttons move, so the lock-screen / Control Centre controls match them. */
const MEDIA_SESSION_SKIP_SECONDS = 15;

const MEDIA_SESSION_ACTIONS: readonly MediaSessionAction[] = [
  "play",
  "pause",
  "seekbackward",
  "seekforward",
  "seekto",
  "nexttrack",
  "previoustrack",
];

/** navigator.mediaSession is absent on some browsers, and jsdom has none at all. */
function mediaSession(): MediaSession | undefined {
  if (typeof navigator === "undefined") return undefined;
  return navigator.mediaSession ?? undefined;
}

/** MediaMetadata is missing wherever mediaSession is (and in tests that only stub the session). */
function createMediaMetadata(track: NowPlayingTrack): MediaMetadata | null {
  const Ctor = globalThis.MediaMetadata;
  if (typeof Ctor !== "function") return null;
  try {
    return new Ctor({
      title: track.title,
      artist: track.subtitle,
      artwork: track.coverUrl === "" ? [] : [{ src: track.coverUrl }],
    });
  } catch {
    return null;
  }
}

/** Not every browser has every action; an unsupported one throws instead of being ignored. */
function setMediaSessionHandler(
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

function trackKeyOf(track: { libraryId: string; id: string }): string {
  return `${track.libraryId}\u0000${track.id}`;
}

interface TrackSaveState {
  lastSavedPosition: number;
  revision: number | undefined;
  inFlight: Set<number>;
}

function initialSavedPosition(track: NowPlayingTrack): number {
  return track.startAt !== undefined && Number.isFinite(track.startAt) ? track.startAt : 0;
}

export function PlayerProvider({ children }: { children: ReactNode }) {
  const audioRef = useRef<HTMLAudioElement>(null);
  // Three pieces of state instead of a track + a queue + a "which one is current" ref: a queue *and* a cursor, plus
  // the single track that was played on its own. `track` is derived, so "advance" is just moving the cursor and
  // there is no second copy of the truth to keep in sync.
  const [queue, setQueue] = useState<NowPlayingTrack[]>([]);
  const [cursor, setCursor] = useState(-1);
  const [standalone, setStandalone] = useState<NowPlayingTrack | undefined>(undefined);
  const track = standalone ?? queue[cursor];
  const [isPlaying, setIsPlaying] = useState(false);
  const [position, setPosition] = useState(0);
  const [duration, setDuration] = useState(0);
  const [videoActive, setVideoActive] = useState(false);
  const videoActiveRef = useRef(false);
  const trackRef = useRef<NowPlayingTrack | undefined>(undefined);
  const isPlayingRef = useRef(false);
  useEffect(() => {
    trackRef.current = track;
  }, [track]);

  const setPlaying = useCallback((value: boolean) => {
    isPlayingRef.current = value;
    setIsPlaying(value);
  }, []);

  // One save state per track; reset whenever a track starts again so a fresh playback quotes no stale revision.
  const saveStatesRef = useRef<Map<string, TrackSaveState>>(new Map());

  const registerTrack = useCallback((target: NowPlayingTrack) => {
    saveStatesRef.current.set(trackKeyOf(target), {
      lastSavedPosition: initialSavedPosition(target),
      revision: undefined,
      inFlight: new Set<number>(),
    });
  }, []);

  const getSaveState = useCallback((target: NowPlayingTrack): TrackSaveState => {
    const key = trackKeyOf(target);
    let state = saveStatesRef.current.get(key);
    if (state === undefined) {
      state = {
        lastSavedPosition: initialSavedPosition(target),
        revision: undefined,
        inFlight: new Set<number>(),
      };
      saveStatesRef.current.set(key, state);
    }
    return state;
  }, []);

  // `loadedmetadata` / `syncSameStream` decide the actual start after the tail guard; only the very first decision
  // for a track should seed the no-spam baseline, never overwrite a position a save has already recorded.
  const seedSaveState = useCallback((target: NowPlayingTrack, startPosition: number) => {
    const key = trackKeyOf(target);
    const state = saveStatesRef.current.get(key);
    if (state === undefined) {
      saveStatesRef.current.set(key, {
        lastSavedPosition: startPosition,
        revision: undefined,
        inFlight: new Set<number>(),
      });
      return;
    }
    if (state.revision === undefined && state.inFlight.size === 0) state.lastSavedPosition = startPosition;
  }, []);

  const saveProgress = useCallback(
    async (
      target: NowPlayingTrack | undefined,
      rawPosition: number,
      rawDuration: number,
      options: { explicitSeek?: boolean } = {},
    ): Promise<void> => {
      if (target === undefined) return;
      if (!Number.isFinite(rawPosition) || rawPosition < 0) return;
      if (!Number.isFinite(rawDuration) || rawDuration <= 0) return;
      const positionSeconds = Math.max(0, Math.min(rawDuration, rawPosition));
      const explicitSeek = options.explicitSeek === true;
      if (!explicitSeek && positionSeconds === 0) return;
      const state = getSaveState(target);
      if (Math.abs(positionSeconds - state.lastSavedPosition) < SAVE_MIN_DELTA_SECONDS) return;
      for (const pending of state.inFlight) {
        if (Math.abs(pending - positionSeconds) < SAVE_MIN_DELTA_SECONDS) return;
      }
      state.inFlight.add(positionSeconds);
      const write: AudioProgressWrite = {
        libraryId: target.libraryId,
        itemId: target.id,
        positionSeconds,
        durationSeconds: rawDuration,
        expectedRevision: state.revision,
        explicitSeek: explicitSeek ? true : undefined,
      };
      const confirm = (saved: AudioProgress): void => {
        state.lastSavedPosition = positionSeconds;
        if (typeof saved.revision === "number") state.revision = saved.revision;
      };
      try {
        try {
          confirm(await saveAudioProgress(write));
        } catch (error) {
          if (!(error instanceof HttpError) || error.status !== 409) return;
          try {
            // Re-read the server's revision and retry exactly once. A deliberate rewind keeps explicit_seek so
            // the monotonic guard accepts it; a passive checkpoint that was behind another device is refused
            // again and dropped here rather than looping.
            const current = await fetchAudioProgress(target.libraryId, target.id);
            confirm(
              await saveAudioProgress({
                ...write,
                expectedRevision: current.revision,
              }),
            );
          } catch {
            // Progress is a convenience: a missing record or failed retry must never affect playback.
          }
        }
      } finally {
        state.inFlight.delete(positionSeconds);
      }
    },
    [getSaveState],
  );

  const flushCurrentTrack = useCallback(() => {
    const element = audioRef.current;
    const current = trackRef.current;
    if (element === null || current === undefined) return;
    void saveProgress(current, element.currentTime, element.duration);
  }, [saveProgress]);

  // A video opening takes over the single media session: the podcast/music track must stop and let go of lock-screen
  // and headset handlers, or a system play command keeps going to the audio element instead of the video.
  const claimVideoSession = useCallback(() => {
    flushCurrentTrack();
    const element = audioRef.current;
    const wasPlaying = isPlayingRef.current || (element !== null && !element.paused);
    if (wasPlaying) {
      setPlaying(false);
      if (element !== null) element.pause();
    }
    videoActiveRef.current = true;
    setVideoActive(true);
    const session = mediaSession();
    if (session !== undefined) {
      for (const action of MEDIA_SESSION_ACTIONS) setMediaSessionHandler(session, action, null);
      session.metadata = null;
      session.playbackState = "none";
    }
    let released = false;
    return () => {
      if (released) return;
      released = true;
      videoActiveRef.current = false;
      setVideoActive(false);
    };
  }, [flushCurrentTrack, setPlaying]);
  const videoSession = useMemo<VideoSession>(() => ({ claim: claimVideoSession }), [claimVideoSession]);

  // When the incoming track points at the same stream URL the audio element's src does not change, so
  // `loadedmetadata` never fires again. Reset the element (or preserve its position for a same-track retap) and
  // sync the transport from what the element actually knows instead of zeroing duration state.
  const syncSameStream = useCallback(
    (nextTrack: NowPlayingTrack, restart: boolean) => {
      const element = audioRef.current;
      if (element === null) {
        setPosition(0);
        setDuration(0);
        return;
      }
      if (!restart) {
        setPosition(element.currentTime);
        if (Number.isFinite(element.duration)) setDuration(element.duration);
        return;
      }
      const wanted = nextTrack.startAt ?? 0;
      const start =
        wanted > 0 && (!Number.isFinite(element.duration) || wanted < element.duration - RESUME_TAIL_SECONDS)
          ? wanted
          : 0;
      element.currentTime = start;
      setPosition(start);
      if (Number.isFinite(element.duration)) setDuration(element.duration);
      seedSaveState(nextTrack, start);
    },
    [seedSaveState],
  );

  const play = useCallback(
    (next: NowPlayingTrack) => {
      const current = trackRef.current;
      const sameTrack = current !== undefined && current.id === next.id && current.libraryId === next.libraryId;
      const sameStream = current !== undefined && current.streamUrl === next.streamUrl;
      if (current !== undefined && !sameTrack) flushCurrentTrack();
      if (!sameTrack) registerTrack(next);
      // Same track again is a no-op: togglePlay handles pause/resume, and re-setting it would restart playback.
      setStandalone((currentStandalone) =>
        currentStandalone?.id === next.id && currentStandalone.libraryId === next.libraryId ? currentStandalone : next,
      );
      setQueue([]);
      setCursor(-1);
      if (sameStream) syncSameStream(next, !sameTrack);
      else {
        setPosition(0);
        setDuration(0);
      }
      setPlaying(true);
    },
    [flushCurrentTrack, registerTrack, setPlaying, syncSameStream],
  );

  const playQueue = useCallback(
    (tracks: NowPlayingTrack[], startIndex = 0) => {
      const next = tracks[startIndex];
      if (next === undefined) return;
      const current = trackRef.current;
      const sameTrack = current !== undefined && current.id === next.id && current.libraryId === next.libraryId;
      const sameStream = current !== undefined && current.streamUrl === next.streamUrl;
      if (current !== undefined && !sameTrack) flushCurrentTrack();
      if (!sameTrack) registerTrack(next);
      setStandalone(undefined);
      setQueue(tracks);
      setCursor(startIndex);
      if (sameStream) syncSameStream(next, !sameTrack);
      else {
        setPosition(0);
        setDuration(0);
      }
      setPlaying(true);
    },
    [flushCurrentTrack, registerTrack, setPlaying, syncSameStream],
  );

  // A track played on its own has no cursor, so a track queued behind it was lost: `advance` saw cursor -1 and
  // stopped when the first one ended. Queueing behind a standalone track now makes it the head of a queue — the same
  // object, so `track` (and the element's src) does not change and playback is not interrupted.
  const standaloneRef = useRef(standalone);
  useEffect(() => {
    standaloneRef.current = standalone;
  }, [standalone]);
  const enqueue = useCallback((next: NowPlayingTrack) => {
    const playing = standaloneRef.current;
    if (playing !== undefined) {
      standaloneRef.current = undefined;
      setStandalone(undefined);
      setQueue(next.id === playing.id && next.libraryId === playing.libraryId ? [playing] : [playing, next]);
      setCursor(0);
      return;
    }
    setQueue((current) => {
      if (current.some((item) => item.id === next.id && item.libraryId === next.libraryId)) return current;
      return [...current, next];
    });
  }, []);

  /** What `onEnded` does: move to the next queued track, or stop. Nothing wraps around — a finished album stops. */
  const advance = useCallback(() => {
    if (cursor === -1 || cursor + 1 >= queue.length) {
      setPlaying(false);
      return;
    }
    const nextTrack = queue[cursor + 1];
    if (nextTrack === undefined) {
      setPlaying(false);
      return;
    }
    const sameStream = trackRef.current?.streamUrl === nextTrack.streamUrl;
    registerTrack(nextTrack);
    if (sameStream) syncSameStream(nextTrack, true);
    else {
      setPosition(0);
      setDuration(0);
    }
    setCursor(cursor + 1);
    setPlaying(true);
  }, [cursor, queue, registerTrack, setPlaying, syncSameStream]);

  const togglePlay = useCallback(() => {
    const next = !isPlayingRef.current;
    if (!next) flushCurrentTrack();
    setPlaying(next);
  }, [flushCurrentTrack, setPlaying]);

  const next = useCallback(() => {
    if (cursor === -1 || cursor + 1 >= queue.length) return;
    const nextTrack = queue[cursor + 1];
    if (nextTrack === undefined) return;
    flushCurrentTrack();
    const sameStream = trackRef.current?.streamUrl === nextTrack.streamUrl;
    registerTrack(nextTrack);
    if (sameStream) syncSameStream(nextTrack, true);
    else {
      setPosition(0);
      setDuration(0);
    }
    setCursor(cursor + 1);
    setPlaying(true);
  }, [cursor, flushCurrentTrack, queue, registerTrack, setPlaying, syncSameStream]);

  const previous = useCallback(() => {
    if (cursor <= 0) return;
    const nextTrack = queue[cursor - 1];
    if (nextTrack === undefined) return;
    flushCurrentTrack();
    const sameStream = trackRef.current?.streamUrl === nextTrack.streamUrl;
    registerTrack(nextTrack);
    if (sameStream) syncSameStream(nextTrack, true);
    else {
      setPosition(0);
      setDuration(0);
    }
    setCursor(cursor - 1);
    setPlaying(true);
  }, [cursor, flushCurrentTrack, queue, registerTrack, setPlaying, syncSameStream]);

  const [volume, setVolumeState] = useState(1);
  const setVolume = useCallback((value: number) => {
    const clamped = Math.max(0, Math.min(1, value));
    setVolumeState(clamped);
    if (audioRef.current !== null) audioRef.current.volume = clamped;
  }, []);

  // Both report the target as the position straight away rather than waiting for the element's next `timeupdate`:
  // a slider released at 2:00 would otherwise flash back to where playback was for a quarter of a second.
  const skip = useCallback(
    (deltaSeconds: number) => {
      const element = audioRef.current;
      if (element === null) return;
      const before = element.currentTime;
      const target = Math.max(0, Math.min(element.duration || 0, element.currentTime + deltaSeconds));
      element.currentTime = target;
      setPosition(target);
      const current = trackRef.current;
      if (current !== undefined) {
        void saveProgress(current, target, element.duration, { explicitSeek: target < before });
      }
    },
    [saveProgress],
  );

  const seekTo = useCallback(
    (seconds: number) => {
      const element = audioRef.current;
      if (element === null) return;
      const before = element.currentTime;
      const target = Math.max(0, Math.min(element.duration || seconds, seconds));
      element.currentTime = target;
      setPosition(target);
      const current = trackRef.current;
      if (current !== undefined) {
        void saveProgress(current, target, element.duration, { explicitSeek: target < before });
      }
    },
    [saveProgress],
  );

  const stop = useCallback(() => {
    flushCurrentTrack();
    setStandalone(undefined);
    setQueue([]);
    setCursor(-1);
    setPlaying(false);
    setPosition(0);
    setDuration(0);
  }, [flushCurrentTrack, setPlaying]);

  // The element is the source of truth for play state, not the other way: a user hitting a system media key or
  // the element simply finishing playback has to be reflected back into isPlaying, not only requests we made.
  useEffect(() => {
    const element = audioRef.current;
    if (element === null || track === undefined) return;
    if (isPlaying) void element.play().catch(() => setPlaying(false));
    else element.pause();
  }, [isPlaying, setPlaying, track]);

  // Throttled checkpoint while playing; `saveProgress` reads the element's currentTime rather than making context
  // consumers re-render on every timeupdate.
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (isPlayingRef.current) flushCurrentTrack();
    }, PROGRESS_CHECKPOINT_MS);
    return () => window.clearInterval(timer);
  }, [flushCurrentTrack]);

  // Last flush when the tab is hidden or unloaded.
  useEffect(() => {
    const flush = () => flushCurrentTrack();
    const onVisibility = () => {
      if (document.visibilityState === "hidden") flush();
    };
    document.addEventListener("visibilitychange", onVisibility);
    window.addEventListener("pagehide", flush);
    return () => {
      document.removeEventListener("visibilitychange", onVisibility);
      window.removeEventListener("pagehide", flush);
    };
  }, [flushCurrentTrack]);

  const hasNext = cursor !== -1 && cursor + 1 < queue.length;
  const hasPrevious = cursor > 0;

  // iPhone lock screen / Control Centre: expose the same track, artwork and transport the in-app player owns.
  // Everything here is best-effort — a browser without the API, an unsupported action, or a throwing metadata
  // constructor must never interrupt playback. Cleared whenever the player has no track, which includes stop().
  useEffect(() => {
    if (videoActiveRef.current) return;
    const session = mediaSession();
    if (session === undefined) return;
    if (track === undefined) {
      session.metadata = null;
      return;
    }
    const metadata = createMediaMetadata(track);
    if (metadata !== null) session.metadata = metadata;
  }, [track, videoActive]);

  useEffect(() => {
    if (videoActiveRef.current) return;
    const session = mediaSession();
    if (session === undefined) return;
    session.playbackState = track === undefined ? "none" : isPlaying ? "playing" : "paused";
  }, [isPlaying, track, videoActive]);

  useEffect(() => {
    if (videoActiveRef.current) return;
    const session = mediaSession();
    if (session === undefined) return;
    const clear = () => {
      for (const action of MEDIA_SESSION_ACTIONS) setMediaSessionHandler(session, action, null);
    };
    if (track === undefined) {
      clear();
      return;
    }
    const handlers: Partial<Record<MediaSessionAction, MediaSessionActionHandler>> = {
      play: () => {
        if (!isPlayingRef.current) togglePlay();
      },
      pause: () => {
        if (isPlayingRef.current) togglePlay();
      },
      seekbackward: () => skip(-MEDIA_SESSION_SKIP_SECONDS),
      seekforward: () => skip(MEDIA_SESSION_SKIP_SECONDS),
      seekto: (details) => {
        const seekTime = details?.seekTime;
        if (typeof seekTime !== "number" || !Number.isFinite(seekTime)) return;
        seekTo(Math.max(0, seekTime));
      },
    };
    if (hasNext) handlers.nexttrack = () => next();
    if (hasPrevious) handlers.previoustrack = () => previous();
    for (const action of MEDIA_SESSION_ACTIONS) {
      setMediaSessionHandler(session, action, handlers[action] ?? null);
    }
    return () => {
      // The video player owns the session while it is open; clearing here would wipe its handlers.
      if (videoActiveRef.current) return;
      clear();
    };
  }, [hasNext, hasPrevious, next, previous, seekTo, skip, togglePlay, track, videoActive]);

  const actions = useMemo<PlayerActions>(() => ({ play, playQueue, enqueue }), [play, playQueue, enqueue]);

  // A separate context from `value`: this one only changes when the track identity or play/pause changes. A card
  // grid reading it is not re-rendered four times a second while the audio's position ticks along.
  const nowPlayingTrack = useMemo<PlayingTrackIdentity | undefined>(
    () => (track === undefined ? undefined : { id: track.id, libraryId: track.libraryId }),
    [track],
  );
  const nowPlaying = useMemo<NowPlayingStatus>(
    () => ({ track: nowPlayingTrack, isPlaying, togglePlay }),
    [nowPlayingTrack, isPlaying, togglePlay],
  );

  const value = useMemo<PlayerState>(
    () => ({
      track,
      isPlaying,
      position,
      duration,
      play,
      playQueue,
      enqueue,
      queue,
      togglePlay,
      skip,
      seekTo,
      next,
      previous,
      hasNext,
      hasPrevious,
      volume,
      setVolume,
      stop,
    }),
    [
      track,
      isPlaying,
      position,
      duration,
      play,
      playQueue,
      enqueue,
      queue,
      togglePlay,
      skip,
      seekTo,
      next,
      previous,
      hasNext,
      hasPrevious,
      volume,
      setVolume,
      stop,
    ],
  );

  return (
    <VideoSessionContext.Provider value={videoSession}>
    <PlayerActionsContext.Provider value={actions}>
    <NowPlayingStatusContext.Provider value={nowPlaying}>
    <PlayerContext.Provider value={value}>
      {children}
      <audio
        ref={audioRef}
        src={track?.streamUrl}
        onTimeUpdate={(event) => setPosition(event.currentTarget.currentTime)}
        onLoadedMetadata={(event) => {
          const element = event.currentTarget;
          setDuration(element.duration);
          // `loadedmetadata` fires once per src, so a saved position is applied once and a pause/resume of the same
          // track never jumps back to it.
          const current = trackRef.current;
          const start = current?.startAt ?? 0;
          const resume =
            start > 0 && (!Number.isFinite(element.duration) || start < element.duration - RESUME_TAIL_SECONDS);
          if (resume) {
            element.currentTime = start;
            setPosition(start);
          }
          if (current !== undefined) seedSaveState(current, resume ? start : 0);
        }}
        // The event handlers, not only the isPlaying effect: the OS pauses on a media key, a headset button or a
        // call, and none of that reaches togglePlay. On error nothing else clears the state either, so a stream
        // that 404s used to leave the transport showing "pause" over silence.
        onPlay={() => setPlaying(true)}
        onPause={(event) => {
          setPlaying(false);
          const current = trackRef.current;
          if (current !== undefined) {
            void saveProgress(current, event.currentTarget.currentTime, event.currentTarget.duration);
          }
        }}
        onError={() => setPlaying(false)}
        onEnded={(event) => {
          const element = event.currentTarget;
          const endedAt =
            Number.isFinite(element.duration) && element.duration > 0 ? element.duration : element.currentTime;
          const current = trackRef.current;
          if (current !== undefined) void saveProgress(current, endedAt, endedAt);
          advance();
        }}
        style={{ display: "none" }}
      />
    </PlayerContext.Provider>
    </NowPlayingStatusContext.Provider>
    </PlayerActionsContext.Provider>
    </VideoSessionContext.Provider>
  );
}

// react-refresh/only-export-components would rather this hook lived in its own file; co-locating a context's
// provider with its one reader is the more common React pattern (same call as ShellVariant.tsx) and not worth a
// second file for two lines.
// eslint-disable-next-line react-refresh/only-export-components
export function usePlayer(): PlayerState {
  const value = useContext(PlayerContext);
  if (value === undefined) throw new Error("usePlayer() used outside <PlayerProvider>");
  return value;
}

/** Use this, not usePlayer(), anywhere that only starts playback. The full state changes on every `timeupdate`
    (about four times a second while anything plays), and a shelf reading it re-rendered its whole grid at that rate
    for a value it never looked at. */
// eslint-disable-next-line react-refresh/only-export-components
export function usePlayerActions(): PlayerActions {
  const value = useContext(PlayerActionsContext);
  if (value === undefined) throw new Error("usePlayerActions() used outside <PlayerProvider>");
  return value;
}

/** The playing track's identity, whether it is playing and the play/pause toggle. Use this (never usePlayer())
    on shelves, grids and rows that draw a now-playing badge: its context value only changes when the track or
    the paused state changes, not on every `timeupdate`. Returns an idle value outside a provider. */
// eslint-disable-next-line react-refresh/only-export-components
export function usePlayerStatus(): NowPlayingStatus {
  return useContext(NowPlayingStatusContext) ?? IDLE_NOW_PLAYING;
}

/** Claim the media session for an open video player; outside a provider this is a harmless no-op. */
// eslint-disable-next-line react-refresh/only-export-components
export function useVideoSession(): VideoSession {
  return useContext(VideoSessionContext) ?? NO_VIDEO_SESSION;
}
