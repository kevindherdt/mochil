import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { ContinueListening } from "../../src/features/discover/ContinueListening";
import type { ContinueAudio } from "../../src/features/discover/api/progress";

afterEach(cleanup);

const episode: ContinueAudio = {
  id: "ep1",
  libraryId: "podcasts",
  kind: "podcasts",
  title: "Merlin: Call of the Wyllt",
  subtitle: "Myths and Legends",
  coverUrl: "/art/ep1",
  streamUrl: "/stream/ep1",
  fraction: 0.25,
  positionSeconds: 900,
  durationSeconds: 3600,
};

// Continue listening shares the wide 16:9 rail and WideCard with Continue watching (Kevin, 24 Dec 2026),
// replacing the 7 Dec boxed resume rows. The audio cover is shown whole, never cropped into the wide frame.
it("draws each item on the wide rail with its progress, time left and whole artwork", () => {
  render(<ContinueListening items={[episode, { ...episode, id: "book1", kind: "audiobooks", title: "Dune", coverUrl: "/art/book1" }]} onPlay={() => {}} />);
  const rail = screen.getByRole("list", { name: "Continue listening" });
  expect(rail.getAttribute("data-variant")).toBe("wide");
  const row = screen.getByRole("button", { name: /Merlin: Call of the Wyllt/ });
  expect(row.textContent).toContain("Myths and Legends");
  expect(row.textContent).toContain("45 min left");
  expect(row.querySelector("[data-progress]")).not.toBeNull();
  expect(row.querySelector("[data-artwork-whole]")).not.toBeNull();
  const audiobook = screen.getByRole("button", { name: /Dune/ });
  expect(audiobook.querySelector("[data-artwork-whole]")).not.toBeNull();
});

it("resumes at the saved position", () => {
  const onPlay = vi.fn();
  render(<ContinueListening items={[episode]} onPlay={onPlay} />);
  fireEvent.click(screen.getByRole("button", { name: /Merlin/ }));
  expect(onPlay).toHaveBeenCalledWith(expect.objectContaining({ id: "ep1", streamUrl: "/stream/ep1", startAt: 900 }));
});

it("does not offer a row it cannot play", () => {
  const onPlay = vi.fn();
  render(<ContinueListening items={[{ ...episode, streamUrl: undefined }]} onPlay={onPlay} />);
  fireEvent.click(screen.getByRole("button", { name: /Merlin/ }));
  expect(onPlay).not.toHaveBeenCalled();
});
