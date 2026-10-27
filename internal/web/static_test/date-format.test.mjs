import test from "node:test";
import assert from "node:assert/strict";
import { relativePublishedDate } from "../static/date-format.js";

const now = Date.parse("2026-08-27T12:00:00Z");

test("missing, zero, and malformed podcast dates remain undisplayed", () => {
  assert.equal(relativePublishedDate("", now), "");
  assert.equal(relativePublishedDate("0001-01-01T00:00:00Z", now), "");
  assert.equal(relativePublishedDate("not-a-date", now), "");
});

test("credible publication dates retain useful relative labels", () => {
  assert.equal(relativePublishedDate("2026-08-27T08:00:00Z", now), "today");
  assert.match(relativePublishedDate("2026-08-20T12:00:00Z", now), /7 days/);
  assert.match(relativePublishedDate("2024-08-27T12:00:00Z", now), /2 years/);
});

test("implausibly distant future dates are hidden", () => {
  assert.equal(relativePublishedDate("2030-01-01T00:00:00Z", now), "");
});
