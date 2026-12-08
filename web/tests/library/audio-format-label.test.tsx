import { afterEach, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { toShelfAudioItem } from "../../src/features/library/api/media";
import { BookCard } from "../../src/ui/BookCard";

afterEach(cleanup);

// Kevin: "the flac badge is not necessary". An audio item carries no container label any more — not on the music
// card, not in the list subtitle, not on an audiobook track's artwork.
it("gives an audio item no format label", () => {
  const item = toShelfAudioItem({ id: "t1", library_id: "music", title: "Oh!", container: "flac" } as never);
  expect(item.formatLabel).toBeUndefined();
});

it("prints no container on an audiobook track's artwork", () => {
  const item = toShelfAudioItem({ id: "t2", library_id: "audiobooks", title: "Chapter 3", container: "mp3" } as never);
  const { container } = render(<BookCard title={item.title} author="" coverUrl="" formatLabel={item.formatLabel} />);
  expect(container.textContent).not.toMatch(/MP3/i);
});
