import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { SeekSlider } from "../../src/ui/SeekSlider";
import { PlaybackControls } from "../../src/ui/PlaybackControls";
import { useSwipeDownToDismiss } from "../../src/features/player/useSwipeDownToDismiss";

afterEach(cleanup);

// The audio slider was bound to the live position and seeked on every step of a drag: each step restarted the stream
// and the next timeupdate pulled the thumb back under the pointer. A drag is now a scrub — the thumb follows the
// pointer, the stream is left alone, and one seek lands on release.
describe("SeekSlider", () => {
  it("follows the pointer while dragging, ignores playback ticks, and seeks once on release", () => {
    const onSeek = vi.fn();
    const { rerender } = render(<SeekSlider label="Position" position={10} duration={100} onSeek={onSeek} />);
    const slider = screen.getByRole("slider", { name: "Position" }) as HTMLInputElement;

    fireEvent.pointerDown(slider);
    fireEvent.change(slider, { target: { value: "40" } });
    fireEvent.change(slider, { target: { value: "60" } });
    rerender(<SeekSlider label="Position" position={11} duration={100} onSeek={onSeek} />);

    expect(slider.value).toBe("60");
    expect(onSeek).not.toHaveBeenCalled();

    fireEvent.pointerUp(slider);
    expect(onSeek).toHaveBeenCalledTimes(1);
    expect(onSeek).toHaveBeenCalledWith(60);
  });

  it("seeks at once from the keyboard, where there is no drag to wait for", () => {
    const onSeek = vi.fn();
    render(<SeekSlider label="Position" position={10} duration={100} onSeek={onSeek} />);
    fireEvent.change(screen.getByRole("slider"), { target: { value: "15" } });
    expect(onSeek).toHaveBeenCalledWith(15);
  });

  it("commits a drag the browser cancels instead of leaving the thumb stranded", () => {
    const onSeek = vi.fn();
    render(<SeekSlider label="Position" position={10} duration={100} onSeek={onSeek} />);
    const slider = screen.getByRole("slider") as HTMLInputElement;
    fireEvent.pointerDown(slider);
    fireEvent.change(slider, { target: { value: "70" } });
    fireEvent.pointerCancel(slider);
    expect(onSeek).toHaveBeenCalledWith(70);
  });

  it("is disabled until the track has a length", () => {
    render(<SeekSlider label="Position" position={0} duration={0} onSeek={() => {}} />);
    expect((screen.getByRole("slider") as HTMLInputElement).disabled).toBe(true);
  });
});

// The big player's progress line was display-only.
it("lets the big player's timeline be dragged", () => {
  const onSeek = vi.fn();
  render(
    <PlaybackControls isPlaying position={30} duration={200} onTogglePlay={() => {}} onSkip={() => {}} onSeek={onSeek} />,
  );
  const slider = screen.getByRole("slider", { name: "Position in the track" });
  fireEvent.pointerDown(slider);
  fireEvent.change(slider, { target: { value: "120" } });
  fireEvent.pointerUp(slider);
  expect(onSeek).toHaveBeenCalledWith(120);
});

// The big player sits inside a swipe-down-to-dismiss wrapper; a drag that starts on a slider is a scrub, not a swipe.
it("does not dismiss the big player when a drag starts on a slider", () => {
  const onDismiss = vi.fn();
  function Harness() {
    const swipe = useSwipeDownToDismiss(onDismiss);
    return (
      <div data-testid="page" onPointerDown={swipe.onPointerDown} onPointerMove={swipe.onPointerMove} onPointerUp={swipe.onPointerUp}>
        <SeekSlider label="Position" position={0} duration={100} onSeek={() => {}} />
      </div>
    );
  }
  render(<Harness />);
  const slider = screen.getByRole("slider");
  fireEvent.pointerDown(slider, { clientY: 100 });
  fireEvent.pointerMove(slider, { clientY: 300 });
  fireEvent.pointerUp(slider, { clientY: 300 });
  expect(onDismiss).not.toHaveBeenCalled();

  const page = screen.getByTestId("page");
  fireEvent.pointerDown(page, { clientY: 100 });
  fireEvent.pointerMove(page, { clientY: 300 });
  fireEvent.pointerUp(page, { clientY: 300 });
  expect(onDismiss).toHaveBeenCalledTimes(1);
});
