// ui/VideoPlayerSurface — the drawing of a video player: the video element's frame, the scrim bars, the scrubber, the
// transport row and the centre play button. Purely presentational (law L2): it owns no source, no progress and no
// state, and every value it shows and every action it offers arrives as a prop.
//
// The feature that plays the film (features/library/VideoPlayback.tsx) passes the <video> element in as a child, so the
// element's ref and its <track> children stay with the code that manages them while the chrome lives here in ui/ where
// screens and features are allowed to get their layout from.
//
// Colours are declared as local custom properties rather than raw values on a background: a player's ground is black
// and its chrome is white over a scrim whatever palette the app uses (the same reasoning that allows #fff over cover
// art), and law L3 wants each such value in one named place.
import type { ReactNode, Ref } from "react";
import { IconButton } from "./IconButton";
import styles from "./VideoPlayerSurface.module.css";

export interface VideoPlayerSurfaceProps {
  /** The <video> element, with its <track> children. Rendered full-bleed under the chrome. */
  video: ReactNode;
  title: string;
  ready: boolean;
  /** A transient, non-fatal line drawn over the live player (e.g. the browser blocked autoplay). */
  notice?: ReactNode;
  /** Subtitle preparation state drawn over the player; loading is pointer-transparent, failure carries a retry icon. */
  subtitleNotice?: ReactNode;
  /** Blocking playback error, drawn over the still-mounted video so native fullscreen and Retry stay usable. */
  error?: ReactNode;
  playing: boolean;
  controlsVisible: boolean;
  fullscreen: boolean;
  /** Seconds. */
  position: number;
  /** Seconds. Zero until the duration is known. */
  duration: number;
  /** How much of the film is buffered, as a percentage — drawn behind the played portion. */
  bufferedPercent: number;
  /** Audio and subtitle menus, built by the feature (they open popovers, which is the feature's business). */
  menus?: ReactNode;
  /** Cue-appearance custom properties (`--cue-*`), from lib/subtitlePreferences. Applied to the wrapper so the ::cue
   *  rule below picks them up; changing a setting restyles the captions without touching the track elements. */
  cueVars?: Record<string, string>;
  onBack: () => void;
  onTogglePlay: () => void;
  onSeekBy: (seconds: number) => void;
  onSeekTo: (seconds: number) => void;
  onSeekStart: () => void;
  onSeekEnd: () => void;
  onToggleFullscreen: () => void;
  /** Opens the playback settings sheet (subtitle appearance, speed). */
  onOpenSettings: () => void;
  /** Rendered last, inside the player box — the settings sheet positions itself against the picture, not the document. */
  overlay?: ReactNode;
  /** The caption block, drawn by us rather than by the browser (see ui/CaptionOverlay). */
  captions?: ReactNode;
  /** Called on any pointer movement; the feature decides whether that reveals the controls. */
  onWake: () => void;
  /** The player box, so the feature can ask this shell element for fullscreen. */
  containerRef?: Ref<HTMLDivElement>;
}

/** "1:04:09" — hours only when there are any, so a sitcom does not read as "0:21:30". */
function formatClock(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "0:00";
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (value: number) => String(value).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
}

export function VideoPlayerSurface({
  video,
  title,
  ready,
  notice,
  subtitleNotice,
  error,
  playing,
  controlsVisible,
  fullscreen,
  position,
  duration,
  bufferedPercent,
  menus,
  cueVars,
  onBack,
  onTogglePlay,
  onSeekBy,
  onSeekTo,
  onSeekStart,
  onSeekEnd,
  onToggleFullscreen,
  onOpenSettings,
  overlay,
  captions,
  onWake,
  containerRef,
}: VideoPlayerSurfaceProps) {
  const playedPercent = duration > 0 ? (position / duration) * 100 : 0;

  return (
    <div
      ref={containerRef}
      className={controlsVisible ? styles.player : `${styles.player} ${styles.idle}`}
      style={cueVars}
      onPointerMove={onWake}
      onPointerDown={onWake}
    >
      {video}

      {!ready && <div className={styles.spinner}>Opening…</div>}
      {notice !== undefined && (
        <div className={styles.notice} role="status">
          {notice}
        </div>
      )}

      {!playing && ready && (
        <IconButton
          icon="play"
          variant="primary"
          size="primary"
          label="Play"
          className={styles.centrePlay}
          onClick={onTogglePlay}
        />
      )}

      {captions}

      {subtitleNotice !== undefined && (
        <div className={styles.subtitleNotice} role="status" aria-live="polite">
          {subtitleNotice}
        </div>
      )}

      <div className={styles.topBar}>
        <IconButton icon="back" label="Back" className={styles.iconButton} onClick={onBack} />
        <div className={styles.titleBlock}>
          <span className={styles.title}>{title}</span>
        </div>
        <div className={styles.topActions}>
          {menus}
          <IconButton
            icon="settings"
            label="Playback settings"
            className={styles.iconButton}
            onClick={onOpenSettings}
          />
        </div>
      </div>

      <div className={styles.bottomBar}>
        <div className={styles.scrubber}>
          <div className={styles.track}>
            <div className={styles.buffered} style={{ width: `${bufferedPercent}%` }} />
            <div className={styles.played} style={{ width: `${playedPercent}%` }} />
            <input
              className={styles.range}
              type="range"
              min={0}
              max={duration > 0 ? duration : 0}
              step={0.1}
              value={position}
              aria-label="Seek"
              onChange={(event) => {
                onSeekStart();
                onSeekTo(Number(event.target.value));
              }}
              onPointerUp={onSeekEnd}
              onKeyUp={onSeekEnd}
              onBlur={onSeekEnd}
            />
          </div>
          <div className={styles.times}>
            <span>{formatClock(position)}</span>
            <span>{formatClock(duration)}</span>
          </div>
        </div>

        {/* Three columns, not one centred row: the transport stays optically centred whatever sits at the right,
            and fullscreen stops being a fourth glyph glued to "forward 15". */}
        <div className={styles.transportRow}>
          <div />
          <div className={styles.transport}>
            <IconButton
              icon="skipBack"
              size="control"
              badge="15"
              label="Back 15 seconds"
              tooltip="Back 15 seconds"
              className={styles.iconButton}
              onClick={() => onSeekBy(-15)}
            />
            <IconButton
              icon={playing ? "pause" : "play"}
              variant="primary"
              size="primary"
              label={playing ? "Pause" : "Play"}
              progress={duration > 0 ? position / duration : undefined}
              className={styles.playButton}
              onClick={onTogglePlay}
            />
            <IconButton
              icon="skipForward"
              size="control"
              badge="15"
              label="Forward 15 seconds"
              tooltip="Forward 15 seconds"
              className={styles.iconButton}
              onClick={() => onSeekBy(15)}
            />
          </div>
          <div className={styles.transportEnd}>
            <IconButton
              icon={fullscreen ? "unfullscreen" : "fullscreen"}
              label={fullscreen ? "Exit fullscreen" : "Fullscreen"}
              pressed={fullscreen}
              className={styles.iconButton}
              onClick={onToggleFullscreen}
            />
          </div>
        </div>
      </div>

      {overlay}

      {error !== undefined && (
        <div className={styles.errorOverlay} role="alert">
          <div className={styles.errorPanel}>{error}</div>
        </div>
      )}
    </div>
  );
}

/** The full-screen error/loading state of the player route (bare shell). Shared so features own no layout. */
export function VideoPlayerMessage({ children }: { children: ReactNode }) {
  return <div className={styles.message}>{children}</div>;
}
