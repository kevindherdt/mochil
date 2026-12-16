import { describe, expect, it } from "vitest";
import { validateField } from "../../src/features/editor/api/editor";

describe("validateField", () => {
  it("rejects a rating outside 0 to 5 or not a number", () => {
    expect(validateField("rating", "6")).toBe("A rating is between 0 and 5 stars.");
    expect(validateField("rating", "-1")).toBe("A rating is between 0 and 5 stars.");
    expect(validateField("rating", "stars")).toBe("A rating is between 0 and 5 stars.");
    expect(validateField("rating", "0")).toBeUndefined();
    expect(validateField("rating", "4.5")).toBeUndefined();
    expect(validateField("rating", "")).toBeUndefined();
  });

  it("rejects malformed identifiers but accepts comma-separated scheme:value pairs", () => {
    const message = "Identifiers look like isbn:978…, hardcover:dune (separate several with commas).";
    expect(validateField("identifiers", "isbn:9780306406157, hardcover:dune")).toBeUndefined();
    expect(validateField("identifiers", "")).toBeUndefined();
    expect(validateField("identifiers", "isbn")).toBe(message);
    expect(validateField("identifiers", "isbn:")).toBe(message);
    expect(validateField("identifiers", ":123")).toBe(message);
    expect(validateField("identifiers", "isbn:123, broken")).toBe(message);
    expect(validateField("identifiers", "bad/scheme:123")).toBe(message);
  });
});
