import { describe, expect, it } from "vitest";
import { Drafts } from "../../src/features/notes/drafts";

const note = (path: string) => ({ kind: "existing" as const, path });

describe("Drafts", () => {
  it("hands back what the reader typed after they navigated away", () => {
    const drafts = new Drafts();
    drafts.stash(note("Projects/Mochil.md"), "a paragraph nobody saved");
    expect(drafts.read(note("Projects/Mochil.md"))).toBe("a paragraph nobody saved");
    expect(drafts.read(note("Projects/Other.md"))).toBeUndefined();
  });

  it("forgets a body once a save credits it", () => {
    const drafts = new Drafts();
    drafts.stash(note("A.md"), "older text");
    drafts.clear(note("A.md"));
    expect(drafts.read(note("A.md"))).toBeUndefined();
  });

  it("keeps half-written new notes apart by folder", () => {
    const drafts = new Drafts();
    drafts.stash({ kind: "new", folder: "Projects" }, "for projects");
    drafts.stash({ kind: "new", folder: "" }, "for the root");
    expect(drafts.read({ kind: "new", folder: "Projects" })).toBe("for projects");
    expect(drafts.read({ kind: "new", folder: "" })).toBe("for the root");
  });

  it("stores nothing when no note is open", () => {
    const drafts = new Drafts();
    drafts.stash(null, "typed into nothing");
    drafts.clear(null);
    expect(drafts.read(null)).toBeUndefined();
  });
});
