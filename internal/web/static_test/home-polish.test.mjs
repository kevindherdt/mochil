import assert from "node:assert/strict";
import test from "node:test";
import { createAlphabetPeek } from "../static/alphabet-peek.js";
import { createCollectionsTab } from "../static/collections-tab.js";
import { createRecentRail } from "../static/recent-rail.js";

test("the A–Z rail wakes on scroll or near the right edge, then rests", async () => {
  const classes = new Set();
  const listeners = {};
  const document = { documentElement: { classList: { add: (n) => classes.add(n), remove: (n) => classes.delete(n) } } };
  const window = { innerWidth: 1000, addEventListener: (type, fn) => (listeners[type] = fn) };
  createAlphabetPeek({ document, window, delay: 5 });
  listeners.pointermove({ clientX: 100 });
  assert.equal(classes.has("rail-awake"), false);
  listeners.pointermove({ clientX: 980 });
  assert.equal(classes.has("rail-awake"), true);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(classes.has("rail-awake"), false);
  listeners.scroll();
  assert.equal(classes.has("rail-awake"), true);
});

function collectionsFixture({ count, selected = false }) {
  const tab = { hidden: false };
  const handlers = {};
  const document = {
    querySelector: () => tab,
    addEventListener: (type, fn) => (handlers[type] = fn),
  };
  const select = { addEventListener: (type, fn) => (handlers[`select:${type}`] = fn) };
  const tabApi = createCollectionsTab({
    document,
    select,
    requestJSON: async () => ({ data: Array.from({ length: count }) }),
    getLibrary: () => "books",
    isSelected: () => selected,
  });
  return { tab, handlers, tabApi };
}

test("Collections tab appears only once a collection exists", async () => {
  const empty = collectionsFixture({ count: 0 });
  await empty.tabApi.refresh();
  assert.equal(empty.tab.hidden, true);
  empty.handlers["collections-changed"]({ detail: { library: "books", count: 2 } });
  assert.equal(empty.tab.hidden, false);

  const open = collectionsFixture({ count: 0, selected: true });
  await open.tabApi.refresh();
  assert.equal(open.tab.hidden, false);
});

test("Recently added fills Home from visible shelves and hides the empty note", async () => {
  const nodes = {
    "#recent-rail": { hidden: true },
    "#recent-track": { innerHTML: "" },
    "#dashboard-empty": { hidden: false },
  };
  const rail = createRecentRail({
    $: (selector) => nodes[selector],
    escapeHTML: (value) => String(value).replace(/</g, "&lt;"),
    requestJSON: async () => ({
      data: [
        { library_id: "books", title: "One <b>", authors: ["A"], read_url: "/r/1", cover_url: "/c/1" },
        { library_id: "hidden", title: "Two", authors: [], read_url: "/r/2", cover_url: "/c/2" },
      ],
    }),
    releaseCovers() {},
    installCoverFallbacks() {},
    isLibraryVisible: (id) => id !== "hidden",
  });
  await rail.load();
  assert.equal(nodes["#recent-rail"].hidden, false);
  assert.equal(nodes["#dashboard-empty"].hidden, true);
  assert.match(nodes["#recent-track"].innerHTML, /One &lt;b>/);
  assert.doesNotMatch(nodes["#recent-track"].innerHTML, /Two/);
});
