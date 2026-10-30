import assert from "node:assert/strict";
import test from "node:test";
import { collectionBody, collectionRequest, fillCollectionFilter } from "../static/editor-collections.js";

const form = (values) => ({ get: (name) => values[name] ?? null });
const ids = ["a", "b"];

test("adding to an existing collection sends its id and the picked books", () => {
  assert.deepEqual(collectionRequest(form({ mode: "add", collection: "c1" }), "books", ids).body, { library: "books", collection: "c1", ids, remove: false });
});

test("taking books out sends remove", () => {
  assert.equal(collectionRequest(form({ mode: "remove", collection: "c1" }), "books", ids).body.remove, true);
});

test("a new collection needs a name, and cannot be a take-out", () => {
  assert.match(collectionRequest(form({ mode: "add", collection: "__new__", name: "  " }), "books", ids).problem, /name/);
  assert.deepEqual(collectionRequest(form({ mode: "add", collection: "__new__", name: " Reread " }), "books", ids).body, { library: "books", name: "Reread", ids });
  assert.ok(collectionRequest(form({ mode: "remove", collection: "__new__", name: "x" }), "books", ids).problem);
});

test("the dialog lists only collections that can be changed by hand, and says why the others are missing", () => {
  const html = collectionBody([{ id: "1", name: "Mine", smart: false, count: 3 }, { id: "2", name: "Auto", smart: true, count: 9 }]);
  assert.match(html, /Mine \(3\)/);
  assert.doesNotMatch(html, /Auto \(/);
  assert.match(html, /fill themselves/);
  assert.match(collectionBody([{ id: "2", name: "Auto", smart: true, count: 9 }]), /value="remove" disabled/);
});

test("the collection list is hidden when there are none, and marks the chosen one", () => {
  const select = { hidden: false, innerHTML: "" };
  fillCollectionFilter(select, [], "");
  assert.equal(select.hidden, true);
  fillCollectionFilter(select, [{ id: "1", name: "A <b>", smart: true, count: 2 }], "1");
  assert.equal(select.hidden, false);
  assert.match(select.innerHTML, /selected>A &lt;b&gt; \(smart\) · 2/);
});
