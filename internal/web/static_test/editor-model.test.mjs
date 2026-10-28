import assert from "node:assert/strict";
import test from "node:test";
import { fieldValue, merge, pendingCount, renumber, replaceText, request, setAll, stage, validate, withPending } from "../static/editor-model.js";

const dune = { id: "a", title: "Dune - Vol 1", authors: ["Frank Herbert"], series: "Dune", series_index: 1 };
const messiah = { id: "b", title: "Dune - Vol 2", authors: ["Frank Herbert"], series: "Dune", series_index: null };

test("staging an edit that matches the book forgets it", () => {
  let pending = stage({}, dune, "title", "Dune");
  assert.deepEqual(pending, { a: { title: "Dune" } });
  pending = stage(pending, dune, "title", "Dune - Vol 1");
  assert.deepEqual(pending, {}, "editing back to the original leaves nothing to save");
  assert.deepEqual(stage({}, dune, "series_index", " 1 "), {}, "1 is already the number");
});

test("the row shows its pending edits, and authors are joined with &", () => {
  const row = withPending(dune, { a: { title: "X", authors: "A & B", series_index: "2.5", series: "S" } });
  assert.deepEqual([row.title, row.authors, row.series_index, row.series], ["X", ["A", "B"], 2.5, "S"]);
  assert.equal(withPending(dune, { a: { series_index: "" } }).series_index, null);
  assert.equal(fieldValue(dune, "authors"), "Frank Herbert");
  assert.equal(pendingCount({ a: { title: "x", series: "y" }, b: { title: "z" } }), 3);
});

test("validation matches what the server accepts", () => {
  assert.match(validate("title", "  "), /empty/);
  assert.match(validate("series_index", "two"), /positive/);
  assert.match(validate("series_index", "0"), /positive/);
  assert.equal(validate("series_index", ""), "", "clearing a number is allowed");
  assert.equal(validate("series_index", "1.5"), "");
  assert.equal(validate("series", ""), "");
});

test("renumber follows the given order, with a start and a step", () => {
  assert.deepEqual(renumber([dune, messiah]), { a: { series_index: "1" }, b: { series_index: "2" } });
  assert.deepEqual(renumber([messiah, dune], 3, 0.5), { b: { series_index: "3" }, a: { series_index: "3.5" } });
});

test("stripping a prefix or replacing text only touches rows that change", () => {
  assert.deepEqual(replaceText([dune, messiah], "title", "dune - ", "", { prefixOnly: true }), { a: { title: "Vol 1" }, b: { title: "Vol 2" } });
  assert.deepEqual(replaceText([dune], "title", "Vol", "Volume"), { a: { title: "Dune - Volume 1" } });
  assert.deepEqual(replaceText([dune], "title", "Vol", "", { matchCase: true }), { a: { title: "Dune - 1" } });
  assert.deepEqual(replaceText([dune], "title", "nothing here"), {}, "no match, no edit");
  assert.deepEqual(replaceText([dune], "title", ""), {}, "an empty search changes nothing");
  assert.deepEqual(replaceText([{ id: "z", title: "a.b" }], "title", ".", "-"), { z: { title: "a-b" } }, "the search is literal text, not a pattern");
  assert.deepEqual(replaceText([{ id: "z", title: "$& cost" }], "title", "cost", "$&"), { z: { title: "$& $&" } }, "the replacement is literal too");
});

test("bulk edits merge into pending and drop edits that change nothing", () => {
  const pending = merge({}, { ...setAll([dune, messiah], "series", "Dune"), ...setAll([dune], "title", "New") }, [dune, messiah]);
  assert.deepEqual(pending, { a: { title: "New" } }, "series already is Dune");
  assert.deepEqual(merge({}, { ghost: { title: "x" } }, [dune]), {}, "an unknown book is ignored");
});

test("the request carries the library, the edits and whether it is only a preview", () => {
  assert.deepEqual(request("books", { a: { title: "x" } }, { preview: true, reset: ["b"] }), { library: "books", changes: { a: { title: "x" } }, reset: ["b"], preview: true });
});
