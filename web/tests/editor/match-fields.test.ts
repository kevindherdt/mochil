import { beforeEach, describe, expect, it } from "vitest";
import { MATCH_WRITABLE, matchFieldsFor, setMatchFieldsFor } from "../../src/features/editor/matchFields";

// A match carries a title, a series, a year and a blurb, and "take the match" used to mean all of them. Sometimes the
// blurb is the point and the series name is the thing that must not move.
describe("which fields a match may write", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("starts with every field a match can carry", () => {
    expect(matchFieldsFor("books")).toEqual([...MATCH_WRITABLE]);
  });

  it("remembers one library's choice without touching another's", () => {
    setMatchFieldsFor("books", ["description", "title"]);
    expect(matchFieldsFor("books")).toEqual(["description", "title"]);
    expect(matchFieldsFor("light-novels")).toEqual([...MATCH_WRITABLE]);
  });

  it("drops a field it cannot write, so the store cannot drift from the tools", () => {
    setMatchFieldsFor("books", ["series", "publisher" as never]);
    expect(matchFieldsFor("books")).toEqual(["series"]);
  });

  it("answers with the same array until the choice changes", () => {
    // useSyncExternalStore compares by identity: a fresh copy on every read is an endless re-render.
    const first = matchFieldsFor("books");
    expect(matchFieldsFor("books")).toBe(first);
    setMatchFieldsFor("books", ["title"]);
    expect(matchFieldsFor("books")).not.toBe(first);
  });
});
