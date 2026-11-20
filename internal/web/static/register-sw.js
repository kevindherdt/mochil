import { watchForUpdates } from "./app-update.js?v=1";

// Registers the service worker once the page has loaded so it never competes with first paint. Failure is
// harmless: the app works the same without it.
export function registerServiceWorker(win = window) {
  if (!("serviceWorker" in win.navigator)) return;
  win.addEventListener("load", () => {
    const worker = win.navigator.serviceWorker;
    // Whether this page was already under a worker. A first install claims the page it is running in, which
    // fires controllerchange — reloading then is the second paint of a page the reader has just seen load,
    // and it happened on every first visit. Only a replacement of a live worker is worth a reload.
    const hadController = Boolean(worker.controller);
    worker.register("/sw.js", { scope: "/" }).catch(() => {});
    worker.addEventListener?.("controllerchange", () => {
      if (!hadController) return;
      if (win.__mochilReloadedForWorker) return;
      win.__mochilReloadedForWorker = true;
      win.location.reload();
    });
    watchForUpdates(win);
  }, { once: true });
}
