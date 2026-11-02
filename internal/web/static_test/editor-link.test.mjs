import assert from "node:assert/strict";
import test from "node:test";
import { showEditorLink } from "../static/editor-link.js";

function run({ modules, probe = 404 }) {
  const link = { hidden: true };
  const document = { querySelector: () => link };
  const fetchImpl = async (url) => {
    if (url === "/api/modules") return { json: async () => modules };
    return { status: probe };
  };
  return showEditorLink(document, fetchImpl).then((shown) => ({ shown, hidden: link.hidden }));
}

test("the link shows for an administrator when the module is on", async () => {
  assert.deepEqual(await run({ modules: [{ id: "editor", enabled: true }] }), { shown: true, hidden: false });
  assert.deepEqual(await run({ modules: { data: [{ id: "editor", enabled: true }] } }), { shown: true, hidden: false });
});

test("it stays hidden when the module is off, or the person is not an administrator", async () => {
  assert.equal((await run({ modules: [{ id: "editor", enabled: false }] })).hidden, true);
  assert.equal((await run({ modules: [{ id: "audio", enabled: true }] })).hidden, true);
  assert.equal((await run({ modules: [{ id: "editor", enabled: true }], probe: 403 })).hidden, true);
});

test("a failing request never breaks the page", async () => {
  const link = { hidden: true };
  assert.equal(await showEditorLink({ querySelector: () => link }, async () => { throw new Error("offline"); }), false);
  assert.equal(link.hidden, true);
});

test("a phone or touch tablet never shows the desktop editor link", async () => {
  const link = { hidden: true };
  const document = { querySelector: () => link, defaultView: { matchMedia: () => ({ matches: false }) } };
  let asked = false;
  assert.equal(await showEditorLink(document, async () => { asked = true; return { json: async () => [{ id: "editor", enabled: true }], status: 200 }; }), false);
  assert.equal(link.hidden, true);
  assert.equal(asked, false);
  const desktop = { querySelector: () => link, defaultView: { matchMedia: () => ({ matches: true }) } };
  assert.equal(await showEditorLink(desktop, async (url) => (url === "/api/modules" ? { json: async () => [{ id: "editor", enabled: true }] } : { status: 200 })), true);
});
