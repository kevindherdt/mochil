import { mountBackdrop } from "./backdrop-controller.js?v=3";
import { mountThemeSettings } from "./theme-settings-template.js?v=8";
import { mountThemeSwatches } from "./theme-swatches.js?v=1";
import { mountVaultSettings } from "./vault-settings-template.js?v=1";
import { mountReaderEngine } from "./reader-engine.js?v=2";
import { savedTapZones } from "./tap-zones.js?v=2";
import { motionReduced } from "./motion-preference.js?v=1";

const palettes = new Set([
  "bobobooks",
  "kiln",
  "nocturne",
  "paper",
  "eink",
]);
// Ids saved by older builds. They wear the nearest of the five rather than being dropped.
const legacyPalettes = {
  dusk: "kiln",
  twilight: "kiln",
  tide: "kiln",
  manjaro: "kiln",
  material: "kiln",
  ember: "bobobooks",
  rosewood: "bobobooks",
  ubuntu: "bobobooks",
};
const canonicalPalette = (value) =>
  palettes.has(value) ? value : legacyPalettes[value] || "bobobooks";
const modes = new Set(["system", "light", "dark"]);
const vaultWidths = new Set(["centered", "wide"]);

export function createThemeController({
  document,
  root,
  toggle,
  paletteSelect,
  modeSelect,
  vaultWidthSelect,
  motionToggle,
  storage,
  media,
}) {
  if (document) {
    mountThemeSettings(document);
    mountThemeSwatches(document);
    mountVaultSettings(document);
    mountReaderEngine(document, storage);
    mountBackdrop(document, root, storage);
    paletteSelect ??= document.querySelector("#theme-palette");
    modeSelect ??= document.querySelector("#theme-mode");
    vaultWidthSelect ??= document.querySelector("#vault-width");
    motionToggle ??= document.querySelector("#reduce-motion");
  }
  let palette = canonicalPalette(storage.getItem("bobobooks-palette"));
  let mode =
    storage.getItem("bobobooks-theme-mode") ||
    storage.getItem("bobobooks-theme") ||
    storage.getItem("opdshelf-theme") ||
    "system";
  // A build that dropped a palette keeps its settings instead of resetting to the default.
  try {
    if (storage.getItem("bobobooks-palette") !== palette) storage.setItem("bobobooks-palette", palette);
  } catch {
    /* private windows can refuse writes; the palette still applies for this visit */
  }
  if (!modes.has(mode)) mode = "system";
  let vaultWidth = storage.getItem("bobobooks-vault-width") || "centered";
  if (!vaultWidths.has(vaultWidth)) vaultWidth = "centered";

  const deviceWantsLessMotion = () => Boolean(document?.defaultView?.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches);
  const reduceMotion = () => motionReduced(storage, palette, deviceWantsLessMotion());

  function apply() {
    const resolved =
      mode === "system" ? (media.matches ? "dark" : "light") : mode;
    root.dataset.palette = palette;
    root.dataset.theme = resolved;
    root.dataset.motion = reduceMotion() ? "reduced" : "full";
    if (motionToggle) motionToggle.checked = reduceMotion();
    toggle?.setAttribute(
      "aria-label",
      resolved === "dark" ? "Use light theme" : "Use dark theme",
    );
    if (paletteSelect) paletteSelect.value = palette;
    if (modeSelect) modeSelect.value = mode;
    if (vaultWidthSelect) vaultWidthSelect.value = vaultWidth;
  }

  function save() {
    storage.setItem("bobobooks-palette", palette);
    storage.setItem("bobobooks-theme-mode", mode);
    apply();
  }

  if (toggle)
    toggle.onclick = () => {
      mode = root.dataset.theme === "dark" ? "light" : "dark";
      save();
    };
  if (paletteSelect)
    paletteSelect.onchange = (event) => {
      palette = canonicalPalette(event.target.value);
      save();
    };
  if (modeSelect)
    modeSelect.onchange = (event) => {
      mode = event.target.value;
      save();
    };
  if (motionToggle)
    motionToggle.onchange = (event) => {
      storage.setItem("bobobooks-reduce-motion", event.target.checked ? "1" : "0");
      apply();
    };
  const tapZonesSelect = document?.querySelector("#tap-zones-default");
  if (tapZonesSelect) {
    tapZonesSelect.value = savedTapZones(storage);
    tapZonesSelect.onchange = (event) => storage.setItem("bobobooks-tap-zones", event.target.value);
  }
  if (vaultWidthSelect)
    vaultWidthSelect.onchange = (event) => {
      vaultWidth = vaultWidths.has(event.target.value) ? event.target.value : "centered";
      storage.setItem("bobobooks-vault-width", vaultWidth);
      vaultWidthSelect.value = vaultWidth;
    };
  media.addEventListener?.("change", () => {
    if (mode === "system") apply();
  });
  apply();

  return { apply };
}
