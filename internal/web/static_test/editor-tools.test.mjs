import assert from "node:assert/strict";
import test from "node:test";
import { TOOLS, mountTools } from "../static/editor-tools.js";
import { COLUMNS, countText } from "../static/editor-model.js";

test("the Tools menu lists every tool and runs the one clicked, then closes", () => {
  let handler;
  const list = { innerHTML: "", addEventListener: (type, fn) => (handler = fn) };
  const details = { open: true };
  const ran = [];
  TOOLS.push({ id: "probe", label: "Probe", hint: "test", run: (context) => ran.push(context.tag) });
  try {
    mountTools({ list, details, context: () => ({ tag: "ctx" }) });
    assert.match(list.innerHTML, /data-tool="count"/);
    assert.match(list.innerHTML, /data-tool="probe"/);
    handler({ target: { closest: () => ({ dataset: { tool: "probe" } }) } });
    assert.deepEqual(ran, ["ctx"]);
    assert.equal(details.open, false);
  } finally {
    TOOLS.pop();
  }
});

test("Words and Pages are read-only, sortable, numeric columns that start hidden", () => {
  for (const id of ["words", "pages"]) {
    const column = COLUMNS.find((c) => c.id === id);
    assert.ok(column, `${id} column exists`);
    assert.equal(column.field, undefined, "not editable");
    assert.equal(column.sort, id);
    assert.equal(column.num, true);
    assert.notEqual(column.on, true, "off until chosen");
  }
  assert.equal(countText(0), "");
  assert.equal(countText(80250), "80,250");
});

test("Check quality starts the check on the selected books, watches it, then reloads and reports", async () => {
  const check = TOOLS.find((tool) => tool.id === "check");
  assert.ok(check);
  const calls = [], said = [];
  const replies = [{ status: "running", current: 1, total: 3 }, { status: "ready", message: "Checked 3 books; no missing covers or unreadable files" }];
  const realTimeout = globalThis.setTimeout;
  globalThis.setTimeout = (fn) => realTimeout(fn, 0);
  try {
    await check.run({
      state: { library: "books", selected: new Set(["a", "b"]) },
      api: async (path, options) => { calls.push([path, options?.method, options?.body]); return options?.method === "POST" ? {} : replies.shift(); },
      status: (text) => said.push(text),
      reload: async () => said.push("reloaded"),
    });
  } finally { globalThis.setTimeout = realTimeout; }
  assert.deepEqual(calls[0], ["/api/metadata/editor/check", "POST", { library: "books", ids: ["a", "b"] }]);
  assert.match(said[0], /Checking 2 selected books/);
  assert.match(said.at(-2), /reloaded/);
  assert.match(said.at(-1), /^Checked 3 books/);
});
