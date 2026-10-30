import assert from "node:assert/strict";
import test from "node:test";
import { changedSections } from "../static/audio-items-patch.js";

test("only the sections whose markup changed are listed", () => {
  assert.deepEqual(changedSections(["a", "b", "c"], ["a", "B", "c"]), [1]);
  assert.deepEqual(changedSections(["a", "b"], ["a", "b"]), []);
  assert.deepEqual(changedSections(["a", "b", "c"], ["A", "b", "C"]), [0, 2]);
});

test("a section that was never remembered counts as changed", () => {
  assert.deepEqual(changedSections([undefined, "b"], ["a", "b"]), [0]);
});

test("a different number of sections means replace everything", () => {
  assert.equal(changedSections(["a"], ["a", "b"]), null);
  assert.equal(changedSections(["a", "b"], ["a"]), null);
});
