// MiniPlayerBar — the shell's docked playback bar (mock-up "small music player look"): presentational only
// (law L2 — the feature component that knows about the player's state lives in features/player/MiniPlayer.tsx
// and wires this). A thin accent-coloured line under the title is the progress; the mock-up's waveform/visualizer
// glyph is left out rather than faked, since nothing here actually analyses the audio.
import { Pause, Play, X } from "lucide-react";
import styles from "./MiniPlayerBar.module.css";

export interface MiniPlayerBarProps {
  title: string;
  subtitle: string;
  coverUrl: string;
  /** 0–1. */
  fraction: number;
  isPlaying: boolean;
  onOpen: () => void;
  onTogglePlay: () => void;
  onStop: () => void;
}

export function MiniPlayerBar({ title, subtitle, coverUrl, fraction, isPlaying, onOpen, onTogglePlay, onStop }: MiniPlayerBarProps) {
  return (
    <div className={styles.bar}>
      <button type="button" className={styles.open} onClick={onOpen}>
        <img className={styles.cover} src={coverUrl} alt="" />
        <span className={styles.text}>
          <span className={styles.title}>{title}</span>
          <span className={styles.subtitle}>{subtitle}</span>
          <span className={styles.progress}>
            <span className={styles.progressFill} style={{ width: `${Math.round(fraction * 100)}%` }} />
          </span>
        </span>
      </button>
      <button type="button" className={styles.control} aria-label={isPlaying ? "Pause" : "Play"} onClick={onTogglePlay}>
        {isPlaying ? <Pause size={18} /> : <Play size={18} />}
      </button>
      <button type="button" className={styles.control} aria-label="Stop" onClick={onStop}>
        <X size={18} />
      </button>
    </div>
  );
}
