// Collections only earn a tab once the reader has made one. Saving a book or
// series to a collection (the bookmark on a card) is always available.
export function createCollectionsTab({ document, requestJSON, select, getLibrary, isSelected }) {
  const button = () =>
    document.querySelector('[data-publication-destination="collections"]');
  let known = new Map();

  function apply(count) {
    const tab = button();
    if (tab) tab.hidden = count === 0 && !isSelected();
  }

  async function refresh() {
    const library = getLibrary();
    if (!library) return;
    try {
      const data = (
        await requestJSON(`/api/collections?library=${encodeURIComponent(library)}`)
      ).data;
      known.set(library, data.length);
    } catch (_) {
      return;
    }
    apply(known.get(library));
  }

  document.addEventListener("collections-changed", (event) => {
    known.set(event.detail.library, event.detail.count);
    if (event.detail.library === getLibrary()) apply(event.detail.count);
  });
  select.addEventListener("change", () => {
    const count = known.get(getLibrary());
    if (count === undefined) refresh();
    else apply(count);
  });
  refresh();
  return { refresh };
}
