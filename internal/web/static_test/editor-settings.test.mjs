import test from "node:test";
import assert from "node:assert/strict";
import { createEditorSettings, editorHermesFeatures } from "../static/editor-settings.js";

// A minimal fake of the bits of #settings-view createEditorSettings touches: the static mount point (as index.html
// now has it), the two tab buttons it toggles, and the feature switches it draws into the mount. Switch elements are
// cached by feature id so a test can flip one's checked state and have every later lookup see it. effectiveModuleState
// (imported from the real modules-settings.js) only looks at settings.modules[id] / module.default_on / library
// kinds, never a module object's own "enabled" field — so modules() here are passed as bare {id} and turned on/off
// via settings.modules, exactly like a real explicit choice in Settings, Modules would be stored.
function fakeDocument() {
  const tabEditor = { hidden: false }; // the Editor section inside Modules; it has no tab of its own any more // the Editor section inside Modules (there is no tab of its own any more)
  const mount = { innerHTML: "", insertAdjacentHTML(position, html) { this.innerHTML += html; } };
  let abilities = null; // created once the mount's HTML "lands"
  const switches = new Map(editorHermesFeatures.map((f) => [f.id, { checked: true, listeners: {} }]));
  const switchEl = (feature) => {
    const state = switches.get(feature.id);
    return { dataset: { feature: feature.id }, getAttribute: () => String(state.checked), setAttribute: (_, value) => { state.checked = value === "true"; } };
  };
  const document = {
    querySelector(selector) {
      if (selector === "#editor-hermes-abilities-mount") return mount;
      if (selector === '[data-settings-panel="editor"]') return tabEditor;
      if (selector === "#editor-hermes-abilities") {
        if (!abilities && mount.innerHTML.includes('id="editor-hermes-abilities"')) abilities = { hidden: false, listeners: {} };
        return abilities;
      }
      if (selector === "#editor-hermes-features") return abilities ? { addEventListener: (type, fn) => (abilities.listeners[type] = fn) } : null;
      return null;
    },
    querySelectorAll(selector) {
      return selector === "#editor-hermes-features [data-feature]" ? editorHermesFeatures.map(switchEl) : [];
    },
  };
  return { document, mount, switches, tabEditor, abilities: () => { document.querySelector("#editor-hermes-abilities"); return abilities; } };
}

const modules = (...onIds) => [{ id: "editor" }, { id: "hermes" }].map((m) => m); // bare ids; state lives in settings.modules
const settingsWith = (moduleState, hermes) => ({ modules: moduleState, ...(hermes ? { hermes } : {}) });

test("mounting the abilities section only inserts it once, into the static mount point", () => {
  const { document, mount } = fakeDocument();
  const $ = (selector) => document.querySelector(selector);
  createEditorSettings({ document, $ });
  assert.match(mount.innerHTML, /id="editor-hermes-abilities"/);
  const afterOneMount = mount.innerHTML;
  createEditorSettings({ document, $ }); // a second settings-page visit must not double-insert
  assert.equal(mount.innerHTML, afterOneMount);
});

test("load hides the editor section unless the editor module is on, and the abilities section unless Hermes is on", () => {
  const { document, tabEditor, abilities } = fakeDocument();
  const $ = (selector) => document.querySelector(selector);
  const settingsModule = createEditorSettings({ document, $ });

  settingsModule.load(settingsWith({ editor: false, hermes: false }), modules());
  assert.equal(tabEditor.hidden, true);
  assert.equal(abilities().hidden, true);

  settingsModule.load(settingsWith({ editor: true, hermes: true }), modules());
  assert.equal(tabEditor.hidden, false);
  assert.equal(abilities().hidden, false);

  settingsModule.load(settingsWith({ editor: true, hermes: false }), modules());
  assert.equal(tabEditor.hidden, false, "the editor section itself only depends on the editor module");
  assert.equal(abilities().hidden, true, "but its Hermes-assisted tools need Hermes specifically");
});

test("write does nothing when the abilities section is hidden, so Hermes's own settings are never touched", () => {
  const { document } = fakeDocument();
  const $ = (selector) => document.querySelector(selector);
  const settingsModule = createEditorSettings({ document, $ });
  settingsModule.load(settingsWith({ editor: true, hermes: false }), modules());
  const target = { hermes: { name: "Hermes", persona: "..." } };
  settingsModule.write(target);
  assert.deepEqual(target, { hermes: { name: "Hermes", persona: "..." } });
});

test("load reflects previously-saved off switches, and write merges them into settings.hermes.features without clobbering other hermes fields", () => {
  const { document, switches } = fakeDocument();
  const $ = (selector) => document.querySelector(selector);
  const settingsModule = createEditorSettings({ document, $ });
  settingsModule.load(settingsWith({ editor: true, hermes: true }, { features: { home: false, isbn: false } }), modules());
  assert.equal(switches.get("isbn").checked, false, "load reads the previously-saved isbn=false");
  assert.equal(switches.get("match").checked, true, "match was never turned off");

  // Already-written hermes settings, as hermesSettings.write() (which must run first) would have left them.
  const target = { hermes: { name: "Hermes", features: { home: false } } };
  settingsModule.write(target);
  assert.deepEqual(target.hermes.features, { home: false, isbn: false });
  assert.equal(target.hermes.name, "Hermes", "hermesSettings's own fields survive the merge");
});

test("write creates settings.hermes fresh if hermesSettings.write() had deleted it, but only when there is something to say", () => {
  const { document, switches } = fakeDocument();
  const $ = (selector) => document.querySelector(selector);
  const settingsModule = createEditorSettings({ document, $ });
  settingsModule.load(settingsWith({ editor: true, hermes: true }), modules());

  const target = {}; // hermesSettings.write() deleted settings.hermes entirely (nothing configured)
  settingsModule.write(target);
  assert.equal(target.hermes, undefined, "both switches default on, so there is nothing to persist");

  switches.get("match").checked = false;
  const target2 = {};
  settingsModule.write(target2);
  assert.deepEqual(target2.hermes.features, { match: false });
});
