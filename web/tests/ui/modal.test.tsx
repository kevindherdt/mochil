// The shared dialog shell (Radix Dialog): every editor panel and dialog now goes through it, so its contract — a
// dialog named by its title, Escape closes it, and focus goes back to the control that opened it — is tested here
// rather than on the dead hand-rolled focus hook it replaced.
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Modal } from "../../src/ui/Modal";

afterEach(cleanup);

function Harness({ onClose }: { onClose?: () => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Open dialog
      </button>
      {open && (
        <Modal
          title="Bulk edit 2 books"
          description="Nothing is written yet."
          onClose={() => {
            setOpen(false);
            onClose?.();
          }}
        >
          <button type="button">Inside</button>
        </Modal>
      )}
    </>
  );
}

describe("Modal", () => {
  it("renders a dialog named by its title with its description", () => {
    render(
      <Modal title="Collections" description="2 books selected." onClose={() => {}}>
        <button type="button">Inside</button>
      </Modal>,
    );
    const dialog = screen.getByRole("dialog", { name: "Collections" });
    expect(dialog.textContent).toContain("2 books selected.");
    expect(screen.getByRole("button", { name: "Inside" })).toBeTruthy();
  });

  it("closes on Escape", () => {
    let closed = 0;
    render(
      <Modal title="Transfer" onClose={() => (closed += 1)}>
        <button type="button">Inside</button>
      </Modal>,
    );
    fireEvent.keyDown(screen.getByRole("dialog", { name: "Transfer" }), { key: "Escape" });
    expect(closed).toBe(1);
  });

  it("moves focus into the dialog and returns it to the opener when it closes", async () => {
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "Open dialog" });
    opener.focus();
    fireEvent.click(opener);
    const dialog = await screen.findByRole("dialog", { name: "Bulk edit 2 books" });
    await waitFor(() => expect(dialog.contains(document.activeElement)).toBe(true));

    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(opener));
  });
});
