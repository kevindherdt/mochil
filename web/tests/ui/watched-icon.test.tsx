// The watched toggle promises a check icon with two shapes that differ without colour (e-ink): an outlined
// check while unwatched, a solid filled check once watched. Accessible names and aria-pressed stay intact.
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { EpisodeList } from "../../src/ui/EpisodeList";
import { Icon } from "../../src/ui/icons";

afterEach(cleanup);

describe("watched control shapes", () => {
  it("uses an outlined check for unwatched and a filled check for watched, keeping names and pressed state", () => {
    const { container } = render(
      <>
        <Icon name="unwatched" />
        <Icon name="watched" />
        <EpisodeList
          episodes={[
            {
              id: "ep-1",
              number: 1,
              title: "Pilot",
              coverUrl: "",
              watched: false,
              watchedLabel: "Mark Pilot as watched",
              onToggleWatched: () => {},
              onOpen: () => {},
            },
            {
              id: "ep-2",
              number: 2,
              title: "Second",
              coverUrl: "",
              watched: true,
              watchedLabel: "Mark Second as unwatched",
              onToggleWatched: () => {},
              onOpen: () => {},
            },
          ]}
        />
      </>,
    );

    const glyphs = container.querySelectorAll("svg");
    const unwatchedGlyph = glyphs[0];
    const watchedGlyph = glyphs[1];
    expect(unwatchedGlyph?.outerHTML).not.toBe(watchedGlyph?.outerHTML);
    expect(unwatchedGlyph?.querySelector("path")?.getAttribute("fill")).not.toBe("currentColor");
    expect(watchedGlyph?.querySelector("path")?.getAttribute("fill")).toBe("currentColor");
    expect(watchedGlyph?.querySelector("path")?.getAttribute("stroke")).toBe("none");

    const unwatched = screen.getByRole("button", { name: "Mark Pilot as watched" });
    const watched = screen.getByRole("button", { name: "Mark Second as unwatched" });
    expect(unwatched.getAttribute("aria-pressed")).toBe("false");
    expect(watched.getAttribute("aria-pressed")).toBe("true");
    expect(unwatched.querySelector("svg")?.outerHTML).not.toBe(watched.querySelector("svg")?.outerHTML);
  });
});
