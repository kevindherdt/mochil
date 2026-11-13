import assert from "node:assert/strict";
import test from "node:test";
import {
  mountThemeSettings,
  themeSettingsHTML,
} from "../static/theme-settings-template.js";

test("appearance template retains palette, brightness, and settings contracts", () => {
  assert.match(themeSettingsHTML, /data-settings-panel="appearance" hidden/);
  assert.match(themeSettingsHTML, /id="theme-palette"/);
  assert.match(themeSettingsHTML, /id="theme-mode"/);
  for (const value of [
    "bobobooks",
    "kiln",
    "nocturne",
    "paper",
    "eink",
    "system",
    "light",
    "dark",
  ])
    assert.match(themeSettingsHTML, new RegExp(`value="${value}"`));
  for (const gone of ["dusk", "twilight", "tide", "rosewood", "ember", "manjaro", "ubuntu", "material"])
    assert.doesNotMatch(themeSettingsHTML, new RegExp(`value="${gone}"`));
  assert.match(themeSettingsHTML, /E-ink removes shadows/);
});

test("appearance settings mount once inside Settings", () => {
  const insertions = [];
  let mounted = false;
  const settings = {
    insertAdjacentHTML(position, markup) {
      insertions.push({ position, markup });
      mounted = true;
    },
  };
  const document = {
    querySelector(selector) {
      return selector === '[data-settings-panel="appearance"]'
        ? mounted
          ? {}
          : null
        : settings;
    },
  };
  mountThemeSettings(document);
  mountThemeSettings(document);
  assert.deepEqual(insertions, [
    { position: "beforeend", markup: themeSettingsHTML },
  ]);
});
