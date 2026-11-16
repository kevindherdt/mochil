// Settings → Modules: switch optional parts of BoboBooks on or off. The core
// (books, comics, manga, reading position, sync, accounts) is always on.
import { iconForModule } from "./settings-icons.js?v=1";
const escapeHTML = (value) =>
  String(value).replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[ch]);

export const modulesPanelHTML = `
  <section class="settings-panel" data-settings-panel="modules" hidden>
    <header><h2>Modules</h2><p>Turn optional features on or off. A module that is off does not run at all.</p></header>
    <div class="system-card module-list" id="module-list"></div>
    <p class="module-note">Books, comics and manga, reading sync and accounts are always on. Turning a module off hides its libraries and stops its background work. Nothing is deleted.</p>
  </section>`;

export function mountModulesSettings(document) {
  if (document.querySelector('[data-settings-panel="modules"]')) return;
  document.querySelector("#settings-view").insertAdjacentHTML("beforeend", modulesPanelHTML);
  // The library editor's options live with the module that switches it on; its section is static markup in index.html
  // because editor-link.js wires the menu checkbox before this lazy module exists, and moving a node keeps that wiring.
  const editor = document.querySelector('[data-settings-panel="editor"]');
  if (editor) document.querySelector('[data-settings-panel="modules"]')?.append(editor);
}

// A module with no explicit setting follows its libraries.
export function effectiveModuleState(module, settings) {
  const explicit = settings?.modules?.[module.id];
  if (typeof explicit === "boolean") return explicit;
  if (module.default_on) return true;
  return (settings?.libraries || []).some((library) => (module.kinds || []).includes(library.kind));
}

export function moduleLibraryCount(module, settings) {
  return (settings?.libraries || []).filter((library) => (module.kinds || []).includes(library.kind)).length;
}

export function moduleRowHTML(module, enabled, count) {
  const usage = !(module.kinds || []).length ? "" : count === 0 ? "No libraries use it yet" : `${count} ${count === 1 ? "library" : "libraries"}${enabled ? "" : " hidden while off"}`;
  return `<div class="module-row"><i class="ico" data-icon="${iconForModule(module.id)}" aria-hidden="true"></i><div><strong>${escapeHTML(module.name)}<em class="module-pill" data-state="${enabled ? "on" : "off"}">${enabled ? "Running" : "Off"}</em></strong><span>${escapeHTML(module.description)}</span>${usage ? `<small>${usage}</small>` : ""}</div><button type="button" class="module-switch" role="switch" aria-checked="${enabled}" aria-label="${escapeHTML(module.name)}" data-module="${escapeHTML(module.id)}"></button></div>`;
}

export function createModulesSettings({ document, $, onDirty = () => {} }) {
  mountModulesSettings(document);
  let modules = [];
  let settings = {};
  let state = {};
  const touched = new Set();

  function render() {
    $("#module-list").innerHTML = modules
      .map((module) => moduleRowHTML(module, state[module.id], moduleLibraryCount(module, settings)))
      .join("");
  }

  return {
    bind() {
      $("#module-list").addEventListener("click", (event) => {
        const button = event.target.closest("[data-module]");
        if (!button) return;
        state[button.dataset.module] = !state[button.dataset.module];
        touched.add(button.dataset.module);
        // Their tabs follow the switch at once, without waiting for Save. Avatar needs Hermes.
        for (const id of ["hermes", "avatar"]) {
          const tab = $(`[data-settings-tab="${id}"]`);
          if (tab) tab.hidden = !(state[id] && (id !== "avatar" || state.hermes));
        }
        const editorSection = $('[data-settings-panel="editor"]');
        if (editorSection) editorSection.hidden = !state.editor;
        // The editor's Hermes-assisted tools section depends on Hermes specifically, not just on the editor module.
        const abilities = $("#editor-hermes-abilities");
        if (abilities) abilities.hidden = !state.hermes;
        render();
        onDirty();
        $(`[data-module="${button.dataset.module}"]`)?.focus();
      });
    },
    load(nextModules, nextSettings) {
      modules = nextModules || [];
      settings = nextSettings || {};
      touched.clear();
      state = Object.fromEntries(modules.map((module) => [module.id, effectiveModuleState(module, settings)]));
      render();
    },
    // True when a switch has been moved since the settings were loaded.
    changed() { return touched.size > 0; },
    // Only switches the user actually moved become explicit settings; the rest
    // keep following their libraries.
    write(target) {
      if (!touched.size) return;
      target.modules = { ...(target.modules || {}) };
      for (const id of touched) target.modules[id] = state[id];
    },
  };
}
