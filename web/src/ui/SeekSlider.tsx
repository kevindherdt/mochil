// SeekSlider — a track position you can drag. One component for the mini bar and the big player, so the two cannot
// drift into different drag behaviour again.
//
// The thing it gets right that a plain controlled range does not: while the pointer is down, the thumb follows the
// pointer and nothing else. The old slider was bound to the live playback position and seeked on every step, so each
// step restarted the stream and the next `timeupdate` pulled the thumb back under the pointer — "the drag slider for
// music doesn't work properly" (Kevin, 7 Dec 2026). Now a drag is a scrub and one seek lands on release; a keyboard
// step has no release to wait for, so it seeks at once. The video scrubber does the same through onSeekStart/End.
//
// The drawn track stays slim (4px) while the input covers the full 44px touch height (audit W9).
//
// The pending value lives in a ref as well as in state: a pointerup dispatched in the same tick as the last change
// would otherwise read the render before it (see useSwipeDownToDismiss for the same trap).
import { useRef, useState, type CSSProperties } from "react";
import styles from "./SeekSlider.module.css";

export interface SeekSliderProps {
  label: string;
  /** Seconds. */
  position: number;
  /** Seconds; 0 while unknown, which disables the slider. */
  duration: number;
  onSeek: (seconds: number) => void;
  className?: string | undefined;
}

export function SeekSlider({ label, position, duration, onSeek, className }: SeekSliderProps) {
  const [scrub, setScrub] = useState<number | undefined>(undefined);
  const dragging = useRef(false);
  const pending = useRef<number | undefined>(undefined);
  const max = duration > 0 ? Math.floor(duration) : 0;
  const shown = scrub ?? Math.min(Math.floor(position), max);
  const fraction = max > 0 ? Math.min(1, Math.max(0, shown / max)) : 0;
  const style = { "--seek-fraction": `${Math.round(fraction * 100)}%` } as CSSProperties;

  const commit = () => {
    const target = pending.current;
    dragging.current = false;
    pending.current = undefined;
    if (target !== undefined) onSeek(target);
    setScrub(undefined);
  };

  return (
    <div className={className === undefined ? styles.wrap : `${styles.wrap} ${className}`} style={style}>
      <span className={styles.track} aria-hidden="true">
        <span className={styles.fill} />
      </span>
      <input
        type="range"
        // A drag on the big player must not also be read as its swipe-down-to-dismiss.
        data-no-swipe=""
        className={styles.slider}
        aria-label={label}
        min={0}
        max={max}
        step={1}
        value={shown}
        disabled={duration <= 0}
        onPointerDown={() => {
          dragging.current = true;
        }}
        onChange={(event) => {
          const value = Number(event.target.value);
          if (dragging.current) {
            pending.current = value;
            setScrub(value);
          } else {
            onSeek(value);
          }
        }}
        onPointerUp={commit}
        onPointerCancel={commit}
        onLostPointerCapture={() => {
          if (dragging.current) commit();
        }}
      />
    </div>
  );
}
