import assert from "node:assert/strict";
import test from "node:test";
import { createReaderHardcover, hardcoverLine } from "../static/reader-hardcover.js";

test("the line says what the book is matched to, and how", () => {
  assert.deepEqual(
    hardcoverLine({ enabled: true, match: { hardcover_title: "Dune", how: "matched", url: "https://hardcover.app/books/dune" } }),
    { text: "Hardcover: Dune (matched by name)", href: "https://hardcover.app/books/dune" },
  );
  assert.equal(hardcoverLine({ enabled: true, match: { hardcover_title: "Rebuild World: Volume 1 Part 2", how: "linked" } }).text, "Hardcover: Rebuild World: Volume 1 Part 2 (linked by you)");
  assert.match(hardcoverLine({ enabled: true, match: { hardcover_id: "42", how: "matched" } }).text, /book 42/);
});

test("a doubtful match asks the reader to check it", () => {
  assert.match(hardcoverLine({ enabled: true, match: { hardcover_title: "Dune", how: "matched", doubt: "Several Hardcover books have this title and author." } }).text, /check this match/);
  assert.doesNotMatch(hardcoverLine({ enabled: true, match: { hardcover_title: "Dune", how: "matched" } }).text, /check/);
});

test("an unmatched or unsent book says so, and nothing shows when the module is off", () => {
  assert.match(hardcoverLine({ enabled: true, match: null, skipped: true }).text, /not matched.*Hardcover shelf/);
  assert.match(hardcoverLine({ enabled: true, match: null, skipped: false }).text, /nothing sent yet/);
  assert.equal(hardcoverLine({ enabled: false, match: null }), null);
  assert.equal(hardcoverLine(null), null);
});

function fixture(response) {
  const line = { hidden: true, textContent: "", children: [], append(...parts) { this.children.push(...parts); } };
  const document = { querySelector: (selector) => (selector === "#hardcover-line" ? line : null), createElement: () => ({}) };
  const requested = [];
  const fetchImpl = async (url) => {
    requested.push(url);
    if (response instanceof Error) throw response;
    return response;
  };
  return { line, requested, reader: createReaderHardcover({ document, library: "light-novels", id: "b 1", fetchImpl }) };
}

test("the reader asks about this book and shows the match with a link", async () => {
  const { line, requested, reader } = fixture({ ok: true, json: async () => ({ enabled: true, match: { hardcover_title: "Dune", how: "matched", url: "https://hardcover.app/books/dune" } }) });
  await reader.refresh();
  assert.equal(requested[0], "/api/metadata/hardcover/match?library=light-novels&book=b%201");
  assert.equal(line.hidden, false);
  assert.equal(line.textContent, "Hardcover: Dune (matched by name)");
  assert.equal(line.children[1].href, "https://hardcover.app/books/dune");
  assert.equal(line.children[1].rel, "noopener noreferrer");
});

test("a reader who may not see it, or a network failure, leaves the line hidden", async () => {
  for (const response of [{ ok: false, status: 403 }, new Error("offline")]) {
    const { line, reader } = fixture(response);
    await reader.refresh();
    assert.equal(line.hidden, true);
  }
});
