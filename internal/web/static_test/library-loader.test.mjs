import test from "node:test";
import assert from "node:assert/strict";
import { createLibraryLoader } from "../static/library-loader.js";

function fixture(savedLibrary = null, libraries = [{ id: "books" }, { id: "manga" }]) {
  const state = {
    libraries: [],
    all: [],
    selected: "",
    ready: false,
  };
  const saved = { "bobobooks-library": savedLibrary };
  const calls = [];
  const loader = createLibraryLoader({
    requestJSON: async () => ({
      data: libraries,
    }),
    libraryVisibility: { setLibraries: (libraries) => libraries },
    readingDashboard: { load: () => calls.push("dashboard") },
    videoLibrary: { loadContinue: () => calls.push("video") },
    audioLibrary: { loadContinue: () => calls.push("audio") },
    libraryState: {
      setAll: (value) => (state.all = value),
      setVisible: (value) => (state.libraries = value),
      initializeSelection: () => {
        state.selected = savedLibrary || state.libraries[0]?.id || "";
        state.ready = true;
      },
      ensureVisible: () => {
        if (!state.libraries.some((item) => item.id === state.selected)) {
          state.selected = state.libraries[0]?.id || "";
          saved["bobobooks-library"] = state.selected;
        }
      },
    },
    renderToolbar: () => calls.push("toolbar"),
    renderAlphabet: () => calls.push("alphabet"),
    isLibraryView: () => true,
    loadCurrentView: () => calls.push("library"),
    setStatus: (message) => calls.push(message),
    onFirstRun: () => calls.push("first-run"),
  });
  return { calls, loader, saved, state };
}

test("initial load restores a visible saved library and refreshes the view", async () => {
  const { calls, loader, state } = fixture("manga");
  await loader.load();
  assert.equal(state.selected, "manga");
  assert.equal(state.ready, true);
  assert.deepEqual(calls.slice(-3), ["toolbar", "alphabet", "library"]);
});

test("hiding the selected library chooses and persists a replacement", () => {
  const { loader, saved, state } = fixture();
  state.all = [{ id: "books" }, { id: "manga" }];
  state.selected = "manga";
  loader.applyVisible([{ id: "books" }]);
  assert.equal(state.selected, "books");
  assert.equal(saved["bobobooks-library"], "books");
});

test("reload validates an already initialized selection", async () => {
  const { loader, state } = fixture("missing");
  await loader.load();
  assert.equal(state.selected, "books");
});

test("an empty first run opens setup instead of loading a missing library", async () => {
  const { calls, loader, state } = fixture(null, []);
  await loader.load();
  assert.equal(state.selected, "");
  assert.equal(state.ready, true);
  assert.equal(calls.at(-1), "first-run");
  assert.equal(calls.includes("library"), false);
});
