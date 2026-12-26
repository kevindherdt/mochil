import { describe, expect, it } from "vitest";
import { formatRemaining, formatTimeLeft } from "../../src/ui/formatTime";

describe("formatRemaining", () => {
  it("speaks in minutes under an hour", () => {
    expect(formatRemaining(23 * 60 + 10)).toBe("23 min left");
    expect(formatRemaining(24 * 60)).toBe("24 min left");
  });
  it("adds hours past an hour, and drops zero minutes", () => {
    expect(formatRemaining(72 * 60)).toBe("1 h 12 min left");
    expect(formatRemaining(112 * 60)).toBe("1 h 52 min left");
    expect(formatRemaining(2 * 3600 + 20)).toBe("2 h left");
  });
  it("never says 0 min, and writes under a minute in its one shared form", () => {
    expect(formatRemaining(25)).toBe("<1 min left");
    expect(formatRemaining(59)).toBe("<1 min left");
    expect(formatRemaining(60)).toBe("1 min left");
  });
  it("says nothing it does not know", () => {
    expect(formatRemaining(Number.NaN)).toBeUndefined();
    expect(formatRemaining(-5)).toBeUndefined();
  });
  it("formats a position/duration pair through the same rule", () => {
    expect(formatTimeLeft(0, 0)).toBeUndefined();
    expect(formatTimeLeft(0, 24 * 60)).toBe("24 min left");
    expect(formatTimeLeft(60, 112 * 60)).toBe("1 h 51 min left");
  });
});
