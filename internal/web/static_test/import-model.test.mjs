import assert from "node:assert/strict";
import test from "node:test";
import { STATUS_FILTERS, chunk, entriesFor, fieldText, parseEdit, sidecarFor, splitPreview, statusesFor, rangeBetween, targetOf, validateEdit, view, withoutRepeatedTargets } from "../static/import-model.js";

const row = { source_path: "S/S - Volume 01.epub", suggested_target: "S/S - Vol 01.epub", proposal: { title: "T", authors: ["A"], series: "S", series_index: 1, identifiers: { isbn: "9" } } };

test("a row shows the guess until the person edits it", () => {
  assert.deepEqual(view(row), { title: "T", authors: ["A"], series: "S", series_index: 1 });
  const edited = view(row, { [row.source_path]: { title: "New", series_index: null } });
  assert.deepEqual([edited.title, edited.series_index, edited.series], ["New", null, "S"]);
  assert.deepEqual(view({ source_path: "x", proposal: {} }), { title: "", authors: [], series: "", series_index: null });
});

test("the target is the recomputed one when there is one, even an empty one", () => {
  assert.equal(targetOf(row), "S/S - Vol 01.epub");
  assert.equal(targetOf(row, { [row.source_path]: "Other/Path.epub" }), "Other/Path.epub");
  assert.equal(targetOf(row, { [row.source_path]: "" }), "", "a book that can no longer be named has no target");
});

test("books without a target are set aside, not renamed", () => {
  const unnamed = { source_path: "u.epub", suggested_target: "" };
  assert.deepEqual(entriesFor([row, unnamed]), { entries: [{ source_path: row.source_path, target_path: "S/S - Vol 01.epub" }], unnamed: ["u.epub"] });
});

test("chunking keeps order and sizes", () => {
  assert.deepEqual(chunk([1, 2, 3, 4, 5], 2), [[1, 2], [3, 4], [5]]);
  assert.deepEqual(chunk([], 100), []);
});

test("a preview splits into ready and blocked with plain reasons", () => {
  const split = splitPreview({ entries: [
    { source_path: "a", target_path: "A", ready: true },
    { source_path: "b", target_path: "B", ready: false, issues: [{ code: "target_exists" }, { code: "something_new", message: "Custom" }] },
  ] });
  assert.deepEqual(split.ready, [{ source_path: "a", target_path: "A" }]);
  assert.deepEqual(split.blocked[0].reasons, ["A file is already saved there", "Custom"]);
});

test("the sidecar carries the edits and the identifiers from the book", () => {
  const sidecar = sidecarFor(row, { [row.source_path]: { authors: ["B", "C"], series_index: 2.5 } });
  assert.deepEqual(sidecar, { title: "T", authors: ["B", "C"], series: "S", series_index: 2.5, identifiers: { isbn: "9" } });
  assert.deepEqual(sidecarFor({ source_path: "x", proposal: {} }).identifiers, {});
});

test("edits are validated and parsed like the editor's", () => {
  assert.match(validateEdit("title", " "), /empty/);
  assert.match(validateEdit("series_index", "0"), /positive/);
  assert.equal(validateEdit("series_index", ""), "");
  assert.deepEqual(parseEdit("authors", "A & B &"), ["A", "B"]);
  assert.deepEqual(parseEdit("authors", "AT&T Labs & B"), ["AT&T Labs", "B"], "an & inside a name is kept");
  assert.equal(parseEdit("series_index", ""), null);
  assert.equal(parseEdit("series_index", "1.5"), 1.5);
  assert.equal(fieldText({ authors: ["A", "B"], series_index: 2, title: "T", series: "" }, "authors"), "A & B");
  assert.equal(fieldText({ authors: [], series_index: null, title: "", series: "" }, "series_index"), "");
});

test("the default filter shows what is new and every filter has a server status list", () => {
  assert.equal(statusesFor("fresh"), "new,new_volume");
  assert.equal(statusesFor("unknown"), "new,new_volume");
  assert.equal(statusesFor("all"), "");
  assert.equal(new Set(STATUS_FILTERS.map(([id]) => id)).size, STATUS_FILTERS.length);
});

test("two books headed for the same name are caught even across batches, ignoring case", () => {
  const out = withoutRepeatedTargets([{ source_path: "a", target_path: "S/S - Vol 01.epub" }, { source_path: "b", target_path: "s/s - vol 01.EPUB" }, { source_path: "c", target_path: "S/S - Vol 02.epub" }]);
  assert.deepEqual(out.ready.map((e) => e.source_path), ["a", "c"]);
  assert.equal(out.blocked[0].source_path, "b");
  assert.match(out.blocked[0].reasons[0], /same|another/i);
});

test("shift-click selects everything between two clicks, in either direction", () => {
  const ids = ["a", "b", "c", "d", "e"];
  assert.deepEqual(rangeBetween(ids, "b", "d"), ["b", "c", "d"]);
  assert.deepEqual(rangeBetween(ids, "d", "b"), ["b", "c", "d"]);
  assert.deepEqual(rangeBetween(ids, "", "c"), ["c"]);
  assert.deepEqual(rangeBetween(ids, "zz", "c"), ["c"]);
  assert.deepEqual(rangeBetween(ids, "a", "nope"), []);
});
