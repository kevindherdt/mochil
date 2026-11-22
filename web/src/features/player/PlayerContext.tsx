// features/player/PlayerContext.tsx — the one `<audio>` element in the whole app (plan §5.6: shell slots, not
// per-screen state). It is mounted once, above the router, so playback survives navigating away from the track
// that started it — the mini player (MiniPlayer.tsx) is the shell's `player` slot, and AudioDetailScreen is the
// "Now Playing" screen the mockup calls the big player; both read this context instead of owning an element.
//
// Scope, honestly: this plays what `/api/audio` already streams (music/podcasts/audiobooks — `stream_url` is
// unconditional there, unlike video's DirectPlay gating). There is no queue/next-track yet (nothing hands this
// context a playlist to advance through), no scrubbing by drag (the progress bar is display-only), and no
// server-side resume position for audio (the book reader's `/api/reading` position tracking has no audio
// equivalent yet). Those are real gaps, not silently skipped — see docs/rewrite-progress.md.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

export interface NowPlayingTrack {
  id: string;
  libraryId: string;
  title: string;
  subtitle: string;
  coverUrl: string;
  formatLabel?: string | undefined;
  streamUrl: string;
}

export interface PlayerState {
  track: NowPlayingTrack | undefined;
  isPlaying: boolean;
  /** Seconds. */
  position: number;
  duration: number;
  play: (track: NowPlayingTrack) => void;
  togglePlay: () => void;
  /** Relative seek, clamped to [0, duration] — the mock-up's -15/+15 buttons. */
  skip: (deltaSeconds: number) => void;
  /** Absolute seek, clamped the same way. An audiobook chapter is a position, not an offset from here. */
  seekTo: (seconds: number) => void;
  stop: () => void;
}

const PlayerContext = createContext<PlayerState | undefined>(undefined);

export function PlayerProvider({ children }: { children: ReactNode }) {
  const audioRef = useRef<HTMLAudioElement>(null);
  const [track, setTrack] = useState<NowPlayingTrack | undefined>(undefined);
  const [isPlaying, setIsPlaying] = useState(false);
  const [position, setPosition] = useState(0);
  const [duration, setDuration] = useState(0);

  const play = useCallback((next: NowPlayingTrack) => {
    setTrack((current) => {
      if (current?.id === next.id) return current; // already this track — togglePlay handles pause/resume
      setPosition(0);
      setDuration(0);
      return next;
    });
    setIsPlaying(true);
  }, []);

  const togglePlay = useCallback(() => setIsPlaying((was) => !was), []);

  const skip = useCallback((deltaSeconds: number) => {
    const element = audioRef.current;
    if (element === null) return;
    element.currentTime = Math.max(0, Math.min(element.duration || 0, element.currentTime + deltaSeconds));
  }, []);

  const seekTo = useCallback((seconds: number) => {
    const element = audioRef.current;
    if (element === null) return;
    element.currentTime = Math.max(0, Math.min(element.duration || seconds, seconds));
  }, []);

  const stop = useCallback(() => {
    setTrack(undefined);
    setIsPlaying(false);
    setPosition(0);
    setDuration(0);
  }, []);

  // The element is the source of truth for play state, not the other way: a user hitting a system media key or
  // the element simply finishing playback has to be reflected back into isPlaying, not only requests we made.
  useEffect(() => {
    const element = audioRef.current;
    if (element === null || track === undefined) return;
    if (isPlaying) void element.play().catch(() => setIsPlaying(false));
    else element.pause();
  }, [isPlaying, track]);

  const value = useMemo<PlayerState>(
    () => ({ track, isPlaying, position, duration, play, togglePlay, skip, seekTo, stop }),
    [track, isPlaying, position, duration, play, togglePlay, skip, seekTo, stop],
  );

  return (
    <PlayerContext.Provider value={value}>
      {children}
      <audio
        ref={audioRef}
        src={track?.streamUrl}
        onTimeUpdate={(event) => setPosition(event.currentTarget.currentTime)}
        onLoadedMetadata={(event) => setDuration(event.currentTarget.duration)}
        onEnded={() => setIsPlaying(false)}
        style={{ display: "none" }}
      />
    </PlayerContext.Provider>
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
