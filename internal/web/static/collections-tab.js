// Collections only earn a tab once the reader has made one. Saving a book or
// series to a collection (the bookmark on a card) is always available.
export function createCollectionsTab({ document, requestJSON, select, getLibrary, isSelected, retryMs = 1500 }) {
  const button = () =>
    document.querySelector('[data-publication-destination="collections"]');
  const known = new Map();
  let retries = 0;

  // Always judges the library that is open now, never the one a reply was for.
  function apply() {
    const tab = button();
    if (!tab) return;
    const count = known.get(getLibrary());
    // Until we know, leave the tab where it is rather than guess it away.
    if (count !== undefined) tab.hidden = count === 0 && !isSelected();
  }

  function retry() {
    if (retries++ < 8) setTimeout(refresh, retryMs);
  }

  async function refresh() {
    const library = getLibrary();
    if (!library) return retry(); // the library list is still loading
    try {
      const data = (
        await requestJSON(`/api/collections?library=${encodeURIComponent(library)}`)
      ).data;
      known.set(library, data.length);
      retries = 0;
    } catch (_) {
      return retry();
    }
    apply();
  }

  document.addEventListener("collections-changed", (event) => {
    known.set(event.detail.library, event.detail.count);
    apply();
  });
  select.addEventListener("change", () => {
    apply(); // what we already know about this library, straight away
    refresh(); // and check again: collections may have changed on another device
  });
  refresh();
  return { refresh };
}
