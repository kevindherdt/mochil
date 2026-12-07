import { describe, expect, it } from "vitest";
import { navPlaces } from "../../src/shell/places";

// The AI page is a general place, not one assistant's name: it lives at /ai.
describe("AI route", () => {
  it("is /ai in the navigation", () => {
    const ai = navPlaces({ hermes: true, editor: false }).find((place) => place.id === "hermes");
    expect(ai?.to).toBe("/ai");
  });
});
