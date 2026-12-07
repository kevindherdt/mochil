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

// The rail drew one 206×266 poster beside a page of empty space when a single episode was half heard, and the
// podcast card had no progress at all. Rows say what "continue" needs: what it is, how far, how long is left.
it("draws each item as a row with its progress and the time left", () => {
  render(<ContinueListening items={[episode]} onPlay={() => {}} />);
  const row = screen.getByRole("button", { name: /Merlin: Call of the Wyllt/ });
  expect(row.textContent).toContain("Myths and Legends");
  expect(row.textContent).toContain("45 min left");
  expect(row.querySelector("[data-progress]")).not.toBeNull();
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
