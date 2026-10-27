import assert from "node:assert/strict";
import test from "node:test";
import { createViewRoute } from "../static/view-route.js";

function fixture({ hash = "", libraries = ["books", "wiki"] } = {}) {
  const state = { view: "dashboard", library: "books", calls: [], pushed: [] };
  const listeners = {};
  const window = {
    location: { hash, pathname: "/", search: "" },
    history: { pushState: (_s, _t, url) => { state.pushed.push(url); window.location.hash = url.slice(url.indexOf("#")); } },
    addEventListener: (type, fn) => (listeners[type] = fn),
  };
  const route = createViewRoute({
    window,
    getView: () => state.view,
    getLibrary: () => state.library,
    hasLibrary: (id) => libraries.includes(id),
    showHome: () => { state.view = "dashboard"; state.calls.push("home"); },
    showSettings: () => { state.view = "settings"; state.calls.push("settings"); },
    showLibrary: (id) => { state.view = "library"; state.library = id; state.calls.push(`library:${id}`); },
  });
  return { state, route, window, listeners };
}

test("views are written to the hash once and not duplicated", () => {
  const { state, route, window } = fixture();
  state.view = "settings";
  route.write();
  route.write();
  assert.deepEqual(state.pushed, ["#/settings"]);
  state.view = "library";
  state.library = "wiki";
  route.write();
  assert.equal(window.location.hash, "#/library/wiki");
  state.view = "dashboard";
  route.write();
  assert.equal(window.location.hash, "#/");
});

test("refresh restores settings and libraries from the hash", () => {
  let f = fixture({ hash: "#/settings" });
  f.route.restore();
  assert.deepEqual(f.state.calls, ["settings"]);
  f = fixture({ hash: "#/library/wiki" });
  f.route.restore();
  assert.deepEqual(f.state.calls, ["library:wiki"]);
  assert.deepEqual(f.state.pushed, [], "restoring never adds history entries");
});

test("unknown libraries fall back to Home and an empty hash changes nothing", () => {
  let f = fixture({ hash: "#/library/gone" });
  f.route.restore();
  assert.deepEqual(f.state.calls, ["home"]);
  f = fixture();
  f.route.restore();
  assert.deepEqual(f.state.calls, []);
});

test("Back and Forward re-apply the hash", () => {
  const f = fixture({ hash: "#/library/books" });
  f.listeners.popstate();
  assert.deepEqual(f.state.calls, ["library:books"]);
  f.window.location.hash = "#/";
  f.listeners.hashchange();
  assert.deepEqual(f.state.calls, ["library:books", "home"]);
});
