// PlaybackControls — the transport row the mock-up's big player shows: -15 / big play-pause circle / +15, with
// elapsed/total time under the timeline. The timeline is a SeekSlider when the caller can seek (drag it, or step it
// from the keyboard) and a plain progress line when it cannot; -15/+15 are real seeks on the one global <audio>.
import { formatTime } from "./formatTime";
import { IconButton } from "./IconButton";
import { SeekSlider } from "./SeekSlider";
import styles from "./PlaybackControls.module.css";


export interface PlaybackControlsProps {
  isPlaying: boolean;
  position: number;
  duration: number;
  onTogglePlay: () => void;
  onSkip: (deltaSeconds: number) => void;
  /** Absolute seek, in seconds. Without it the timeline is display-only. */
  onSeek?: ((seconds: number) => void) | undefined;
  /** False when the screen's shared detail header already carries the one round primary action. */
  showPrimary?: boolean | undefined;
}

export function PlaybackControls({
  isPlaying,
  position,
  duration,
  onTogglePlay,
  onSkip,
  onSeek,
  showPrimary = true,
}: PlaybackControlsProps) {
  const fraction = duration > 0 ? position / duration : 0;
  return (
    <div className={styles.controls}>
      <div className={styles.timeline}>
        {onSeek === undefined ? (
          <span className={styles.bar}>
            <span className={styles.barFill} style={{ width: `${Math.round(fraction * 100)}%` }} />
          </span>
        ) : (
          <SeekSlider
            className={styles.slider}
            label="Position in the track"
            position={position}
            duration={duration}
            onSeek={onSeek}
          />
        )}
        <span className={styles.times}>
          <span>{formatTime(position)}</span>
          <span>{formatTime(duration)}</span>
        </span>
      </div>
      <div className={styles.row}>
        <IconButton
          icon="skipBack"
          size="control"
          badge="15"
          label="Back 15 seconds"
          tooltip="Back 15 seconds"
          onClick={() => onSkip(-15)}
        />
        {showPrimary && (
          <IconButton
            icon={isPlaying ? "pause" : "play"}
            variant="primary"
            size="primary"
            label={isPlaying ? "Pause" : "Play"}
            progress={duration > 0 ? fraction : undefined}
            onClick={onTogglePlay}
          />
        )}
        <IconButton
          icon="skipForward"
          size="control"
          badge="15"
          label="Forward 15 seconds"
          tooltip="Forward 15 seconds"
          onClick={() => onSkip(15)}
        />
      </div>
    </div>
  );
}
