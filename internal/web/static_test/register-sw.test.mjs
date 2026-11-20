import assert from "node:assert/strict";
import test from "node:test";
import { registerServiceWorker } from "../static/register-sw.js";

test("registers the worker after load, scoped to the whole app", async () => {
  const calls = [];
  let onLoad;
  const win = {
    navigator: { serviceWorker: { register: (...args) => { calls.push(args); return Promise.resolve(); } } },
    addEventListener: (type, fn) => { if (type === "load") onLoad = fn; },
  };
  registerServiceWorker(win);
  assert.equal(calls.length, 0, "nothing runs before the page has loaded");
  onLoad();
  assert.deepEqual(calls, [["/sw.js", { scope: "/" }]]);
});

test("browsers without service workers and failed registrations are harmless", async () => {
  registerServiceWorker({ navigator: {}, addEventListener: () => assert.fail("must not listen") });
  let onLoad;
  registerServiceWorker({
    navigator: { serviceWorker: { register: () => Promise.reject(new Error("blocked")) } },
    addEventListener: (_t, fn) => (onLoad = fn),
  });
  await onLoad();
});

// A first install claims the page it is already running in, which fires controllerchange. Reloading on that
// is the "it loads, and then loads again" flicker at first paint; only a worker replacing a live one is worth
// a reload.
function fixture({ controller = null } = {}) {
  const listeners = {};
  const reloads = [];
  const worker = {
    controller,
    register: async () => {},
    addEventListener: (type, fn) => { listeners[type] = fn; },
  };
  const win = {
    navigator: { serviceWorker: worker },
    location: { reload: () => reloads.push(1) },
    addEventListener: (type, fn) => { listeners[`win:${type}`] = fn; },
    setInterval: () => 0,
    clearInterval: () => {},
    document: { querySelectorAll: () => [], addEventListener() {}, visibilityState: "visible", createElement: () => ({ style: {} }) },
    fetch: async () => ({ ok: false }),
  };
  registerServiceWorker(win);
  listeners["win:load"]();
  return { listeners, reloads };
}

test("a first install does not reload the page it just took over", () => {
  const { listeners, reloads } = fixture({ controller: null });
  listeners.controllerchange?.();
  assert.equal(reloads.length, 0);
});

test("a worker replacing a live one reloads exactly once", () => {
  const { listeners, reloads } = fixture({ controller: {} });
  listeners.controllerchange?.();
  listeners.controllerchange?.();
  assert.equal(reloads.length, 1);
});
