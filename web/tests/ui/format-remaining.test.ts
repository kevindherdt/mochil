import { describe, expect, it } from "vitest";
import { formatRemaining } from "../../src/ui/formatTime";

describe("formatRemaining", () => {
  it("speaks in minutes under an hour", () => {
    expect(formatRemaining(23 * 60 + 10)).toBe("23 min left");
  });
  it("adds hours past an hour, and drops zero minutes", () => {
    expect(formatRemaining(72 * 60)).toBe("1 h 12 min left");
    expect(formatRemaining(2 * 3600 + 20)).toBe("2 h left");
  });
  it("never says 0 min", () => {
    expect(formatRemaining(25)).toBe("Less than a minute left");
  });
  it("says nothing it does not know", () => {
    expect(formatRemaining(Number.NaN)).toBeUndefined();
    expect(formatRemaining(-5)).toBeUndefined();
  });
});
