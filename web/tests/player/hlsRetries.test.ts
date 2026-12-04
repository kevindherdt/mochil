import { describe, expect, it } from "vitest";
import { hlsRetries } from "../../src/lib/hlsRetries";

describe("hlsRetries", () => {
  it("backs off and stops after three consecutive fatal network errors", () => {
    const retries = hlsRetries();
    expect(retries.fail()).toBe(500);
    expect(retries.fail()).toBe(1000);
    expect(retries.fail()).toBe(2000);
    expect(retries.fail()).toBeUndefined();
    expect(retries.fail()).toBeUndefined();
  });

  it("restores the allowance once a fragment arrived", () => {
    // The reported defect: three recoveries in one playback used up the allowance, so the fourth blip was fatal.
    const retries = hlsRetries();
    for (let attempt = 0; attempt < 3; attempt += 1) {
      expect(retries.fail()).toBe(500);
      retries.healthy();
    }
    expect(retries.fail()).toBe(500);
  });

  it("counts failures that follow a recovery, not failures in total", () => {
    const retries = hlsRetries();
    expect(retries.fail()).toBe(500);
    retries.healthy();
    expect(retries.fail()).toBe(500);
    expect(retries.fail()).toBe(1000);
    retries.healthy();
    expect(retries.fail()).toBe(500);
  });
});
