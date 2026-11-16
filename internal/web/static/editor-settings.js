// Settings → Modules → Editor: whether the library editor appears in the Home/library menu, and which Hermes-assisted tools
// it may use. The section and its #editor-menu-toggle checkbox are static in index.html (not inserted by this
// module) because editor-link.js wires that checkbox up eagerly at page load, before this settings module — which
// is lazy-loaded only once the Settings view opens — would otherwise exist to insert it. Only the Hermes-assisted
// tools section, which genuinely needs settings/module data to draw, is inserted here.
//
// Those two ability switches share storage with settings.hermes.features (the same key namespace hermes-settings.js
// writes its own features into), because Hermes stays the one place that feature state is stored even though these
// two are edited here, since they are specifically editor tools. write() must run after hermesSettings.write() so
// its merge is not clobbered.
import { effectiveModuleState } from "./modules-settings.js?v=17";

export const editorHermesFeatures = [
  { id: "match", label: "Ask about Hardcover matches", note: "Tools, Ask Hermes about Hardcover matches: she settles books where the Hardcover title search was unsure. She can only pick one of Hardcover's own candidates." },
  { id: "isbn", label: "Ask about ISBNs", note: "Tools, Ask Hermes about ISBNs: she settles books where the ISBN search was unsure or found none. She can only pick a number that is really in the book." },
];

export const editorHermesAbilitiesHTML = `
  <div class="system-card provider-fields" id="editor-hermes-abilities" hidden>
    <section class="provider-field">
      <strong>Hermes-assisted tools</strong>
      <div class="module-list" id="editor-hermes-features">
        ${editorHermesFeatures.map((f) => `<div class="module-row"><div><strong>${f.label}</strong><span>${f.note}</span></div><button type="button" class="module-switch" role="switch" aria-checked="true" aria-label="${f.label}" data-feature="${f.id}"></button></div>`).join("")}
      </div>
      <div class="provider-field-footer"><small>These ask the helper model configured in Settings, Hermes. Switching one off hides its Tools button and tells Hermes not to use it.</small></div>
    </section>
  </div>`;

export function createEditorSettings({ document, $, onDirty = () => {} }) {
  if (!document.querySelector("#editor-hermes-abilities")) document.querySelector("#editor-hermes-abilities-mount")?.insertAdjacentHTML("beforeend", editorHermesAbilitiesHTML);
  let savedFeatures = {};
  return {
    bind() {
      $("#editor-hermes-features").addEventListener("click", (event) => {
        const button = event.target.closest("[data-feature]");
        if (!button) return;
        button.setAttribute("aria-checked", String(button.getAttribute("aria-checked") !== "true"));
        onDirty();
      });
    },
    // The section (inside Settings, Modules) shows only while the editor module is on; the Hermes-assisted tools section inside it shows only while
    // Hermes is also on, since they can only fail without it.
    load(settings, modules = []) {
      const editorModule = modules.find((item) => item.id === "editor");
      $('[data-settings-panel="editor"]').hidden = !(Boolean(editorModule) && effectiveModuleState(editorModule, settings));
      const hermesModule = modules.find((item) => item.id === "hermes");
      $("#editor-hermes-abilities").hidden = !(Boolean(hermesModule) && effectiveModuleState(hermesModule, settings));
      savedFeatures = settings?.hermes?.features || {};
      for (const box of document.querySelectorAll("#editor-hermes-features [data-feature]")) box.setAttribute("aria-checked", String(savedFeatures[box.dataset.feature] !== false));
    },
    write(target) {
      if ($("#editor-hermes-abilities").hidden) return; // not offered, so not touched: following defaults is kept
      const off = Object.fromEntries([...document.querySelectorAll("#editor-hermes-features [data-feature]")].filter((box) => box.getAttribute("aria-checked") !== "true").map((box) => [box.dataset.feature, false]));
      target.hermes = target.hermes || {};
      const features = { ...(target.hermes.features || {}) };
      for (const feature of editorHermesFeatures) {
        if (off[feature.id] === false) features[feature.id] = false;
        else delete features[feature.id];
      }
      if (Object.keys(features).length) target.hermes.features = features;
      else delete target.hermes.features;
      if (!Object.keys(target.hermes).length) delete target.hermes;
    },
  };
}
