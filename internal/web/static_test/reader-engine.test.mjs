import assert from "node:assert/strict";
import test from "node:test";
import { engineKey, mountReaderEngine, readerEngine } from "../static/reader-engine.js";

const memory = (initial = {}) => {
  const values = { ...initial };
  return { getItem: (key) => values[key] ?? null, setItem: (key, value) => (values[key] = String(value)), values };
};

test("Readium is the default and unknown values fall back to it", () => {
  assert.equal(readerEngine(memory()), "readium");
  assert.equal(readerEngine(memory({ [engineKey]: "mystery" })), "readium");
  assert.equal(readerEngine({ getItem() { throw new Error("blocked"); } }), "readium");
});

test("a saved choice applies and the address can override it once", () => {
  const storage = memory({ [engineKey]: "classic" });
  assert.equal(readerEngine(storage), "classic");
  assert.equal(readerEngine(storage, "?engine=readium"), "readium");
  assert.equal(readerEngine(memory(), "?engine=classic"), "classic");
});

test("the Settings row saves the chosen engine and starts on the saved one", () => {
  const storage = memory({ [engineKey]: "readium" });
  let select;
  let color;
  const card = {
    querySelector: (selector) => (selector === "#reader-engine" ? select : selector === "#read-along-color" ? color : null),
    insertAdjacentHTML() {
      select = { value: "", listener: null, addEventListener(type, fn) { this.listener = fn; } };
      color = { value: "", listener: null, addEventListener(type, fn) { this.listener = fn; } };
    },
  };
  mountReaderEngine({ querySelector: () => card }, storage);
  assert.equal(select.value, "readium");
  select.value = "classic";
  select.listener();
  assert.equal(storage.values[engineKey], "classic");
  assert.equal(color.value, "amber");
  color.value = "blue";
  color.listener();
  assert.equal(storage.values["bobobooks-read-along-color"], "blue");
});
