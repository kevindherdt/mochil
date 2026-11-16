import assert from "node:assert/strict";
import test from "node:test";
import { createModulesSettings, effectiveModuleState, moduleLibraryCount, moduleRowHTML } from "../static/modules-settings.js";

const video = { id: "video", name: "Video", description: "Movies and TV.", kinds: ["movies", "tv", "anime"] };
const audio = { id: "audio", name: "Audio", description: "Music.", kinds: ["music"] };

test("a module follows its libraries until the user decides", () => {
  const books = { libraries: [{ kind: "books" }] };
  assert.equal(effectiveModuleState(video, books), false);
  assert.equal(effectiveModuleState(video, { libraries: [{ kind: "tv" }] }), true);
  assert.equal(effectiveModuleState(video, { libraries: [{ kind: "tv" }], modules: { video: false } }), false);
  assert.equal(effectiveModuleState(audio, { libraries: [], modules: { audio: true } }), true);
  assert.equal(moduleLibraryCount(video, { libraries: [{ kind: "tv" }, { kind: "movies" }, { kind: "books" }] }), 2);
});

test("rows say what is affected and expose an accessible switch", () => {
  const off = moduleRowHTML(video, false, 2);
  assert.match(off, /2 libraries hidden while off/);
  assert.match(off, /role="switch" aria-checked="false"/);
  assert.match(moduleRowHTML(video, true, 1), /1 library</);
  assert.match(moduleRowHTML(video, false, 0), /No libraries use it yet/);
  assert.doesNotMatch(moduleRowHTML({ ...video, name: "<b>x" }, true, 0), /<b>x/);
});

function fixture(settings) {
  const elements = new Map();
  const list = { innerHTML: "", listener: null, addEventListener(_t, fn) { this.listener = fn; } };
  elements.set("#module-list", list);
  const document = { querySelector: () => ({}), };
  let dirty = 0;
  const $ = (selector) => elements.get(selector) || { focus() {} };
  const modules = createModulesSettings({ document, $, onDirty: () => dirty++ });
  modules.bind();
  modules.load([video, audio], settings);
  return { modules, list, dirtyCount: () => dirty };
}

test("only switches the user moved become explicit settings", () => {
  const settings = { libraries: [{ kind: "tv" }], modules: { audio: false } };
  const { modules, list, dirtyCount } = fixture(settings);
  const target = JSON.parse(JSON.stringify(settings));
  modules.write(target);
  assert.deepEqual(target.modules, { audio: false }, "nothing touched, nothing changed");
  list.listener({ target: { closest: () => ({ dataset: { module: "video" } }) } });
  list.listener({ target: { closest: () => ({ dataset: { module: "audio" } }) } });
  assert.equal(dirtyCount(), 2);
  modules.write(target);
  assert.deepEqual(target.modules, { audio: true, video: false });
});

test("the Editor section inside Modules moves in once and follows the editor switch", () => {
  const editor = { hidden: true, parent: null };
  const panel = { appended: [], append(node) { this.appended.push(node); node.parent = this; } };
  const view = { insertAdjacentHTML() { panel.mounted = true; } };
  const list = { innerHTML: "", listener: null, addEventListener(_t, fn) { this.listener = fn; } };
  const document = {
    querySelector: (selector) => selector === '[data-settings-panel="modules"]' ? (panel.mounted ? panel : null) : selector === '[data-settings-panel="editor"]' ? editor : view,
  };
  const elements = new Map([["#module-list", list], ['[data-settings-panel="editor"]', editor]]);
  const $ = (selector) => elements.get(selector) || { focus() {} };
  const modules = createModulesSettings({ document, $, onDirty() {} });
  assert.deepEqual(panel.appended, [editor], "editor section nested in the Modules panel");
  modules.bind();
  modules.load([{ id: "editor", name: "Editor", kinds: [] }, video], { modules: { editor: false } });
  assert.equal(editor.hidden, true);
  list.listener({ target: { closest: () => ({ dataset: { module: "editor" } }) } });
  assert.equal(editor.hidden, false, "switching the editor on shows its section at once");
});
