import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useModalFocus } from "../../src/lib/useModalFocus";

function Probe({ onClose }: { onClose: () => void }) {
  const ref = useModalFocus<HTMLDivElement>(onClose);
  return (
    <div ref={ref} tabIndex={-1} role="dialog" aria-modal="true">
      <button>first</button>
      <button>last</button>
    </div>
  );
}

afterEach(cleanup);

describe("useModalFocus", () => {
  it("moves focus into the dialog when it opens", () => {
    render(<Probe onClose={() => {}} />);
    expect(document.activeElement).toBe(screen.getByText("first"));
  });

  it("closes on Escape even though nothing inside was focused by the user", () => {
    const onClose = vi.fn();
    render(<Probe onClose={onClose} />);
    (document.activeElement as HTMLElement).blur();
    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("keeps Tab inside, wrapping from last to first and back", () => {
    render(<Probe onClose={() => {}} />);
    screen.getByText("last").focus();
    fireEvent.keyDown(document.activeElement as HTMLElement, { key: "Tab" });
    expect(document.activeElement).toBe(screen.getByText("first"));
    fireEvent.keyDown(document.activeElement as HTMLElement, {
      key: "Tab",
      shiftKey: true,
    });
    expect(document.activeElement).toBe(screen.getByText("last"));
  });

  it("puts focus back on what opened it", () => {
    const opener = document.createElement("button");
    document.body.appendChild(opener);
    opener.focus();
    const { unmount } = render(<Probe onClose={() => {}} />);
    unmount();
    expect(document.activeElement).toBe(opener);
    opener.remove();
  });
});
