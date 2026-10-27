// Keeps the current view in the URL hash so refresh, Back and Forward land on
// the same place: "#/" Home, "#/settings", "#/library/<id>".
export function createViewRoute({ window, getView, getLibrary, hasLibrary, showHome, showSettings, showLibrary }) {
  let applying = false;

  function current() {
    const view = getView();
    if (view === "settings") return "#/settings";
    if (view === "library" && getLibrary()) return `#/library/${encodeURIComponent(getLibrary())}`;
    return "#/";
  }

  function write() {
    if (applying) return;
    const next = current();
    const hash = window.location.hash || "#/";
    if (next === hash) return;
    // Home is the root: only keep a hash while somewhere else.
    window.history.pushState(null, "", next === "#/" ? window.location.pathname + window.location.search + "#/" : next);
  }

  function restore() {
    const hash = window.location.hash || "#/";
    applying = true;
    try {
      if (hash === "#/settings") showSettings();
      else if (hash.startsWith("#/library/")) {
        const id = decodeURIComponent(hash.slice("#/library/".length));
        if (hasLibrary(id)) showLibrary(id);
        else showHome();
      } else if (getView() !== "dashboard") showHome();
    } finally {
      applying = false;
    }
  }

  window.addEventListener("popstate", restore);
  window.addEventListener("hashchange", restore);
  return { write, restore };
}
