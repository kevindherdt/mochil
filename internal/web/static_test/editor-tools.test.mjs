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
