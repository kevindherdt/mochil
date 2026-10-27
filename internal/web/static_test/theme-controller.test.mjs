import test from "node:test";
import assert from "node:assert/strict";
import { createThemeController } from "../static/theme-controller.js";

function fixture(values = {}, dark = true) {
  const saved = { ...values };
  const storage = {
    getItem: (key) => saved[key] ?? null,
    setItem: (key, value) => {
      saved[key] = value;
    },
  };
  const toggle = {
    setAttribute(name, value) {
      this[name] = value;
    },
  };
  const paletteSelect = {};
  const modeSelect = {};
  const vaultWidthSelect = {};
  const root = { dataset: {} };
  const media = {
    matches: dark,
    addEventListener(_name, listener) {
      this.listener = listener;
    },
  };
  createThemeController({
    root,
    toggle,
    paletteSelect,
    modeSelect,
    vaultWidthSelect,
    storage,
    media,
  });
  return { saved, storage, toggle, paletteSelect, modeSelect, vaultWidthSelect, root, media };
}

test("theme controller validates stored values and follows the device", () => {
  const state = fixture(
    { "bobobooks-palette": "invalid", "bobobooks-theme-mode": "system" },
    false,
  );
  assert.equal(state.root.dataset.palette, "bobobooks");
  assert.equal(state.root.dataset.theme, "light");
  assert.equal(state.toggle["aria-label"], "Use dark theme");
});

test("theme controls persist palette and explicit brightness", () => {
  const state = fixture();
  state.paletteSelect.onchange({ target: { value: "eink" } });
  state.modeSelect.onchange({ target: { value: "dark" } });
  state.vaultWidthSelect.onchange({ target: { value: "wide" } });
  assert.equal(state.saved["bobobooks-palette"], "eink");
  assert.equal(state.saved["bobobooks-theme-mode"], "dark");
  assert.equal(state.root.dataset.palette, "eink");
  assert.equal(state.root.dataset.theme, "dark");
  assert.equal(state.saved["bobobooks-vault-width"], "wide");
});
