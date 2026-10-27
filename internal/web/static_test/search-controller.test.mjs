import test from "node:test";
import assert from "node:assert/strict";
import { createSearchController } from "../static/search-controller.js";

function control() {
  return {
    attributes: {},
    setAttribute(name, value) {
      this.attributes[name] = String(value);
    },
    getAttribute(name) {
      return this.attributes[name];
    },
    focus() {
      this.focused = true;
    },
  };
}

test("search controller opens, focuses, and closes on Escape", () => {
  const toggle = control(),
    panel = control(),
    input = control();
  let keydown;
  input.addEventListener = (_type, listener) => {
    keydown = listener;
  };
  const masthead = {
    classList: {
      toggle(_name, value) {
        masthead.searching = value;
      },
    },
  };
  createSearchController({
    masthead,
    panel,
    toggle,
    input,
    label: () => "Search documents",
    onSearch() {},
    requestFrame: (callback) => callback(),
  });
  toggle.onclick();
  assert.equal(masthead.searching, true);
  assert.equal(input.focused, true);
  let prevented = false;
  keydown({
    key: "Escape",
    preventDefault() {
      prevented = true;
    },
  });
  assert.equal(prevented, true);
  assert.equal(panel.inert, true);
  assert.equal(toggle.focused, true);
  assert.equal(toggle.attributes["aria-label"], "Search documents");
});

test("Enter commits the current query and restores the library navigation", () => {
  const toggle = control(), panel = control(), input = control();
  let keydown, searches = 0;
  input.addEventListener = (_type, listener) => { keydown = listener; };
  const masthead = { classList: { toggle(_name, value) { masthead.searching = value; } } };
  createSearchController({ masthead, panel, toggle, input, label: () => "Search music", onSearch: () => { searches++; }, requestFrame: callback => callback() });
  toggle.onclick();
  let prevented = false;
  keydown({ key: "Enter", isComposing: false, preventDefault() { prevented = true; } });
  assert.equal(prevented, true);
  assert.equal(searches, 1);
  assert.equal(masthead.searching, false);
  assert.equal(panel.inert, true);
  assert.equal(toggle.attributes["aria-expanded"], "false");
});
