import { describe, expect, it } from "vitest";
import { emptyTargetText } from "../../src/features/import/targetText";

// A name the server could not work out is not a missing title. Saying "needs a title" sent people to fix the wrong thing.
describe("the text of an empty import target", () => {
  it("asks for a title only when the title is what is missing", () => {
    expect(emptyTargetText("title")).toBe("needs a title");
  });
  it("says the name is unavailable when the naming request failed", () => {
    expect(emptyTargetText("failed")).toBe("name unavailable");
  });
  it("says it is working while the request is in flight", () => {
    expect(emptyTargetText("pending")).toBe("working it out…");
  });
});
