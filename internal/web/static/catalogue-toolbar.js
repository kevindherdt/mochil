import { mountLibraryHub } from "./library-hub.js?v=1";
import { mountLibraryPills } from "./library-pills.js?v=1";
import { captureCataloguePlace, restoreCataloguePlace } from "./catalogue-place.js?v=1";

export function createCatalogueToolbar({
  $,
  escapeHTML,
  storage = localStorage,
  libraryState,
  getCollectionMode,
  setCollectionMode,
  // Called when the reader moves to another shelf or view, so a selection that points at the old one can go.
  onLibraryChanged = () => {},
  getBrowseMode,
  getSeriesLayout,
  setSeriesLayout,
  getItemLayout,
  setItemLayout,
  isVideoLibrary,
  isAudioLibrary,
  isDocumentLibrary,
  isVaultLibrary = () => false,
  renderAlphabet,
  loadCurrentView,
  reflowCollection = () => false,
  capturePlace = () => captureCataloguePlace(),
  restorePlace = (place) => restoreCataloguePlace(place),
  getActiveView = () => 'library',
  openHome = () => {},
  openLibrary = () => {},
  openSettings = () => {},
  openEditor = () => {},
  openHermes = () => {},
  extraDestinations = () => [],
  onRendered = () => {},
}) {
  // One Covers/List switch for whatever shelf is open. The per-shelf selects
  // stay in the page (hidden) as the state video and document shelves read.
  function activeLayout() {
    if (isVideoLibrary()) return $("#video-layout").value;
    if (isDocumentLibrary()) return $("#document-layout").value;
    return getItemLayout();
  }

  function renderBrowseControls() {
    $("#series-layout").value = getSeriesLayout();
    $("#item-layout").value = getItemLayout();
    const layout = activeLayout();
    $("#view-menu")
      .querySelectorAll("[data-layout]")
      .forEach((button) =>
        button.setAttribute("aria-pressed", String(button.dataset.layout === layout)),
      );
  }

  function chooseLayout(value) {
    for (const id of isVideoLibrary() ? ["#video-layout"] : isDocumentLibrary() ? ["#document-layout"] : []) {
      $(id).value = value;
      $(id).onchange?.({ target: $(id) });
      renderBrowseControls();
      return;
    }
    setSeriesLayout(value);
    setItemLayout(value);
    storage.setItem("mochil-series-layout", value);
    storage.setItem("mochil-item-layout", value);
    renderBrowseControls();
    if (getCollectionMode() && reflowCollection()) return;
    const place = capturePlace();
    loadCurrentView();
    restorePlace(place);
  }


  // The page names itself on every browse mode, not only when the flat book catalogue happens to render: the
  // Series and Authors views showed a bare page with no title at all.
  // The design's library switcher is a row of pills, not a menu: the same list the dock and the shelf menu use.
  const libraryPills = mountLibraryPills({
    document: globalThis.document,
    escapeHTML,
    libraries: () => libraryState.visible().filter((library) => !/wiki|documents|vault|notes/i.test(library.id || '')),
    selected: () => libraryState.selected(),
    onPick: (id) => { if (id && id !== libraryState.selected()) openShelf(id); },
  });

  const libraryHub = mountLibraryHub({
    document: globalThis.document,
    escapeHTML,
    libraries: () => libraryState.visible(),
    onPick: (id) => openShelf(id),
  });

  /** Opening a shelf goes through the shelf menu's own change handler, which also rewrites the route. */
  function openShelf(id) {
    libraryHub.hide();
    const select = $("#filters");
    if (select) {
      select.value = id;
      select.dispatchEvent(new Event("change", { bubbles: true }));
      return;
    }
    libraryState.select(id);
    loadCurrentView();
  }

  // The dock's Library button asks for the hub rather than the last shelf.
  globalThis.document?.addEventListener?.("mochil:library-hub", () => libraryHub.show());

  // The bar names where you are and offers the way back, as the design's sub-screens do.
  const backButton = $("#masthead-back");
  const mastheadTitle = $("#masthead-title");
  if (backButton) backButton.onclick = () => libraryHub.show();

  function syncMasthead() {
    // Five stylesheets have opinions about this row. Inline styles end the argument: title grows, actions sit right.
    const bar = globalThis.document?.querySelector?.(".masthead");
    const actions = bar?.querySelector?.(".masthead-actions");
    const title = mastheadTitle;
    // The bar was shrink-wrapping to its contents (~143px of a 390px screen), which is why auto margins had
    // nothing to push against: everything sat in a narrow strip on the left.
    if (bar) {
      bar.style.width = "100%";
      bar.style.justifyContent = "flex-start";
      // Without wrapping, the chips could not leave the bar's single line no matter what basis they asked for.
      bar.style.flexWrap = "wrap";
    }
    // The context row was 231px of the 390px bar even with nothing in it, so the actions could never reach the
    // edge. An empty context row is not rendered at all.
    const context = bar?.querySelector?.(".shell-context");
    if (context) {
      const empty = !(context.textContent || "").trim() && !context.querySelector?.("img, button:not([hidden])");
      context.style.display = empty ? "none" : "";
      // The chips row sat on the same flex line as the actions, so the auto margin could only push the search
      // as far as the chips. The design puts the chips on their own line under the bar.
      context.style.flexBasis = "100%";
      context.style.order = "5";
    }
    if (actions) { actions.style.marginLeft = "auto"; actions.style.flex = "0 0 auto"; }
    if (title) { title.style.flex = "1 1 auto"; title.style.minWidth = "0"; }
    const inHub = libraryHub.isOpen() || !libraryState.selected();
    if (backButton) backButton.hidden = inHub;
    if (mastheadTitle) {
      const shelf = libraryState.visible().find((library) => library.id === libraryState.selected());
      mastheadTitle.textContent = inHub ? "Library" : String(shelf?.name || "").trim();
    }
  }

  function renderShelfHead() {
    // The toolbar is exercised headless in the tests, where there is no document: go through the injected $.
    const title = $("#shelf-title");
    const meta = $("#shelf-meta");
    if (!title || !meta) return;
    const selector = $("#filters");
    const option = selector?.selectedOptions?.[0];
    const view = getActiveView();
    const name = view === "dashboard" ? "Home" : view === "settings" ? "Settings" : (option?.textContent || "").trim();
    title.textContent = name;
    // The menu knows how many items a shelf holds; the catalogue replaces this with the exact total once loaded.
    libraryPills.render();
    syncMasthead();
    const count = Number(option?.dataset?.count);
    meta.textContent = Number.isFinite(count) && count > 0 ? `${count} ${count === 1 ? "item" : "items"}` : "";
  }

  function render() {
    const libraries = libraryState.visible();
    // Settings and the editor are pages in this menu rather than icons in the top bar.
    const options = [{ id: "__home__", name: "Home" }, ...libraries, ...extraDestinations(), { id: "__settings__", name: "Settings" }];
    const selector = $("#filters");
    selector.innerHTML = options
      .map(
        (item) =>
          `<option value="${escapeHTML(item.id)}" data-kind="${escapeHTML(item.kind || ({ __home__: "home", __settings__: "settings", __editor__: "editor", __hermes__: "hermes" })[item.id] || "")}"${Number.isFinite(item.count) ? ` data-count="${item.count}"` : ""}>${escapeHTML(item.name)}</option>`,
      )
      .join("");
    selector.value = getActiveView() === 'dashboard' ? '__home__' : getActiveView() === 'settings' ? '__settings__' : libraryState.selected();
    renderShelfHead();
    const videoShelf = isVideoLibrary();
    const audioShelf = isAudioLibrary();
    const documentShelf = isDocumentLibrary();
    const vaultShelf = isVaultLibrary();
    const collectionMode = getCollectionMode();
    const publicationDestinations = $("#publication-destinations");
    if (publicationDestinations)
      publicationDestinations.hidden = videoShelf || audioShelf || documentShelf;
    $("#view-menu").hidden = audioShelf || vaultShelf;
    $(".browse-controls").hidden = audioShelf;
    const audioBrowseHead = $(".audio-browse-head");
    if (audioBrowseHead && !audioShelf) audioBrowseHead.hidden = true;
    $("#search").placeholder = documentShelf
      ? "Document title or folder"
      : "Titles, authors, series";
    $("#search-panel .sr-only").textContent = documentShelf
      ? "Search documents"
      : "Search books";
    renderBrowseControls();
    onRendered();
  }

  function bind() {
    $("#filters").onchange = (event) => {
      if(event.target.value==='__home__'){openHome();event.target.focus();return}
      if (event.target.value === "__settings__") { openSettings(); event.target.focus(); return; }
      if (event.target.value === "__hermes__") { openHermes(); render(); event.target.focus(); return; }
      if (event.target.value === "__editor__") { openEditor(); render(); event.target.focus(); return; }
      // Re-picking the library already on screen is a no-op; from Settings or
      // Home it still has to take you there.
      if (event.target.value === libraryState.selected() && getActiveView() === "library") return;
      setCollectionMode(false);
      onLibraryChanged();
      libraryState.select(event.target.value);
      render();
      event.target.focus();
      openLibrary();
    };
    $("#view-menu")
      .querySelectorAll("[data-layout]")
      .forEach((button) => {
        button.onclick = () => chooseLayout(button.dataset.layout);
      });
    renderBrowseControls();
  }

  return { bind, render, renderBrowseControls };
}
