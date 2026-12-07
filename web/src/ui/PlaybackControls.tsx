// PlaybackControls — the transport row the mock-up's big player shows: -15 / big play-pause circle / +15, with
// elapsed/total time under the timeline. The timeline is a SeekSlider when the caller can seek (drag it, or step it
// from the keyboard) and a plain progress line when it cannot; -15/+15 are real seeks on the one global <audio>.
import { Pause, Play, RotateCcw, RotateCw } from "lucide-react";
import { formatTime } from "./formatTime";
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
}

export function PlaybackControls({ isPlaying, position, duration, onTogglePlay, onSkip, onSeek }: PlaybackControlsProps) {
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
        <button type="button" className={styles.skip} aria-label="Back 15 seconds" onClick={() => onSkip(-15)}>
          <RotateCcw size={20} />
        </button>
        <button type="button" className={styles.play} aria-label={isPlaying ? "Pause" : "Play"} onClick={onTogglePlay}>
          {isPlaying ? <Pause size={28} /> : <Play size={28} />}
        </button>
        <button type="button" className={styles.skip} aria-label="Forward 15 seconds" onClick={() => onSkip(15)}>
          <RotateCw size={20} />
        </button>
      </div>
    </div>
  );
}
