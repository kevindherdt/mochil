import { describe, expect, it } from "vitest";
import { navPlaces, sidebarHighlight } from "../../src/shell/places";

// The sidebar marks exactly one row as "you are here". With the shelves group under the places, a shelf and the
// Library place used to light up together on the library screen — two answers to one question.
const places = navPlaces({ hermes: true, editor: true });
const shelves = ["books", "music", "audiobooks"];

function lit(pathname: string, activeShelf: string | undefined): string[] {
  const highlight = sidebarHighlight(pathname, places, shelves, activeShelf);
  return [highlight.place, highlight.shelf].filter((id): id is string => id !== undefined);
}

describe("sidebarHighlight", () => {
  it("lights only the shelf on the library screen", () => {
    expect(lit("/library", "music")).toEqual(["music"]);
    expect(lit("/library/", "music")).toEqual(["music"]);
    expect(lit("/", "books")).toEqual(["books"]);
  });

  it("lights the Library place, not a shelf, on a page inside the library", () => {
    expect(lit("/library/book/books/abc", "books")).toEqual(["library"]);
    expect(lit("/library/show/anime/x", "anime")).toEqual(["library"]);
  });

  it("falls back to the Library place when the shelf is not in the list", () => {
    expect(lit("/library", "gone")).toEqual(["library"]);
    expect(lit("/library", undefined)).toEqual(["library"]);
  });

  it("lights only the place everywhere else", () => {
    expect(lit("/discover", "books")).toEqual(["discover"]);
    expect(lit("/settings/appearance", "books")).toEqual(["settings"]);
    expect(lit("/ai", "books")).toEqual(["hermes"]);
  });

  it("lights nothing on a page no row stands for", () => {
    expect(lit("/player", "books")).toEqual([]);
  });
});
