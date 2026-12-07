// SeekSlider — a track position you can drag. One component for the mini bar and the big player, so the two cannot
// drift into different drag behaviour again.
//
// The thing it gets right that a plain controlled range does not: while the pointer is down, the thumb follows the
// pointer and nothing else. The old slider was bound to the live playback position and seeked on every step, so each
// step restarted the stream and the next `timeupdate` pulled the thumb back under the pointer — "the drag slider for
// music doesn't work properly" (Kevin, 7 Dec 2026). Now a drag is a scrub and one seek lands on release; a keyboard
// step has no release to wait for, so it seeks at once. The video scrubber does the same through onSeekStart/End.
//
// The pending value lives in a ref as well as in state: a pointerup dispatched in the same tick as the last change
// would otherwise read the render before it (see useSwipeDownToDismiss for the same trap).
import { useRef, useState } from "react";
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

  const commit = () => {
    const target = pending.current;
    dragging.current = false;
    pending.current = undefined;
    if (target !== undefined) onSeek(target);
    setScrub(undefined);
  };

  return (
    <input
      type="range"
      // A drag on the big player must not also be read as its swipe-down-to-dismiss.
      data-no-swipe=""
      className={className === undefined ? styles.slider : `${styles.slider} ${className}`}
      aria-label={label}
      min={0}
      max={max}
      step={1}
      value={scrub ?? Math.min(Math.floor(position), max)}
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
  );
}
