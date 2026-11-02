import { createBookCards } from "./book-cards.js?v=16";
import { createCollections } from "./collections.js?v=19";
import { createReadingDashboard } from "./reading-dashboard.js?v=17";
import { createJumpBackIn } from "./jump-back-in.js?v=14";
import { createDeferredVideoController } from "./deferred-video-controller.js?v=13";
import { createDeferredAudioController } from "./deferred-audio-controller.js?v=69";
import { createDeferredRouteControllers } from "./deferred-route-controllers.js?v=105";
import { createContinuousPager } from "./continuous-pager.js?v=4";
import { createLibraryViewRouter } from "./library-view-router.js?v=3";
import { createBookSelection } from "./book-selection.js?v=4";
import { createCatalogAlphabet } from "./catalog-alphabet.js?v=3";
import { createMediaSectionNavigator } from "./media-section-navigator.js?v=2";
import { createBoundedWindow } from "./bounded-window.js?v=1";
import { requestJSON } from "./http-json.js?v=2";
import { loadPlaybackQualityPolicy } from "./playback-quality.js?v=2";
import { createLibraryVisibility } from "./library-visibility.js?v=4";
import { createActivityMonitor } from "./activity-monitor.js?v=5";
import { createFinishedRail } from "./finished-rail.js?v=7";
import { createThemeController } from "./theme-controller.js?v=15";
import { createSearchController } from "./search-controller.js?v=2";
import { bindPopupDismissal } from "./popup-controller.js?v=1";
import { createShellLayout } from "./shell-layout.js?v=2";
import { createAppViewController } from "./app-view-controller.js?v=2";
import { createViewRoute } from "./view-route.js?v=4";
import { registerServiceWorker } from "./register-sw.js?v=2";
import { errorSpec, renderStatePanel } from "./state-panel.js?v=2";
import { createCatalogueToolbar } from "./catalogue-toolbar.js?v=14";
import { createLibraryLoader } from "./library-loader.js?v=4";
import { createLibraryState } from "./library-state.js?v=2";
import { createPublicationCatalogues } from "./publication-catalogues.js?v=25";
import { createSpatialNavigation } from "./spatial-navigation.js?v=1";
import { createStatusToast } from "./status-toast.js?v=1";
import { createLibraryMenu } from "./library-menu.js?v=3";
import { createAlphabetPeek } from "./alphabet-peek.js?v=1";
import { createPublicationDestinations } from "./publication-destinations.js?v=8";
import { escapeHTML } from "./html.js?v=1";
import { installViewportActionMenus } from "./viewport-action-menus.js?v=2";
import { createEditorMenu, editorAvailable } from "./editor-link.js?v=3";
import { followKeyboard } from "./keyboard-viewport.js?v=1";

const $ = (selector) => document.querySelector(selector);
const $$ = (selector) => [...document.querySelectorAll(selector)];
$("#shell-context").append($(".library-tools"));

const libraryState = createLibraryState();
let browseMode = localStorage.getItem("bobobooks-browse-by") || "series";
if (!["series", "authors", "books"].includes(browseMode)) browseMode = "series";
let seriesLayout = localStorage.getItem("bobobooks-series-layout") || "covers";
let itemLayout = localStorage.getItem("bobobooks-item-layout") || "covers";
let collectionMode = false;
let activeBucket = "";
let bookCatalogue;
let seriesCatalogue, authorCatalogue, continueCatalogue;
createActivityMonitor({ document, $, escapeHTML, requestJSON });
installViewportActionMenus({ document, window }); followKeyboard(window);

const {
  author,
  bookmarkIcon,
  bookMarkup,
  installCoverFallbacks,
  releaseCovers,
} = createBookCards({ escapeHTML });
const collectionsController = createCollections({
  document,
  $,
  $$,
  escapeHTML,
  requestJSON,
  bookMarkup,
  installCoverFallbacks,
  getSelectedLibrary: libraryState.selected,
  getItemLayout: () => itemLayout,
  isActive: () => collectionMode,
  abortBrowse: () => {
    bookCatalogue?.abort();
    seriesCatalogue?.abort();
    authorCatalogue?.abort();
    continueCatalogue?.abort();
  },
});
collectionsController.bind();
createBookSelection({ document, collections: collectionsController, reload: () => loadCurrentView() });
loadPlaybackQualityPolicy(requestJSON);

let libraryLoader;
const libraryVisibility = createLibraryVisibility({
  onChange: (visibleLibraries) => libraryLoader.applyVisible(visibleLibraries),
});
function activateLibraries(ids) {
  if (typeof libraryVisibility.show === "function") {
    libraryVisibility.show(ids);
    return;
  }
  // A browser or reverse proxy may briefly retain an older dependency during
  // a rolling deploy. Saving must still succeed; reloading discovery exposes
  // newly created libraries because they cannot already be hidden locally.
  libraryLoader?.load();
}
const readingDashboard = createReadingDashboard({
  document,
  $,
  $$,
  escapeHTML,
  requestJSON,
  releaseCovers,
  installCoverFallbacks,
  isLibraryVisible: libraryVisibility.isVisible,
});
const jumpBackIn = createJumpBackIn({ document, $, escapeHTML, requestJSON, releaseCovers, installCoverFallbacks, isLibraryVisible: libraryVisibility.isVisible })
const finishedRail = createFinishedRail({ document, $, escapeHTML, requestJSON, releaseCovers, installCoverFallbacks, isLibraryVisible: libraryVisibility.isVisible })
// Home loads Continue reading (kept for its data) and Jump back in together.
const loadContinueReading = readingDashboard.load;
readingDashboard.load = (...args) => {
  jumpBackIn.load();
  finishedRail.load();
  return loadContinueReading(...args);
};
const mediaNavigator = createMediaSectionNavigator($("#media-alphabet"));
const videoLibrary = createDeferredVideoController({
  document,
  $,
  escapeHTML,
  requestJSON,
  isLibraryVisible: libraryVisibility.isVisible,
  setNavigation: (...args) => {
    if (!$("#video-index").hidden) mediaNavigator.show(...args);
  },
});
const audioLibrary = createDeferredAudioController({
  document,
  $,
  escapeHTML,
  requestJSON,
  isLibraryVisible: libraryVisibility.isVisible,
  setNavigation: (...args) => {
    if (!$("#audio-index").hidden) mediaNavigator.show(...args);
  },
});
const deferredRoutes = createDeferredRouteControllers({
  document, $, $$, escapeHTML, requestJSON, libraryVisibility,
  setDocumentNavigation: (...args) => {
    if (!$("#document-index").hidden) mediaNavigator.show(...args);
  },
  onLibraryActivated: activateLibraries,
  onSettingsSaved: () => libraryLoader.load(),
});
createSpatialNavigation({container:$("#books"),selector:".book-open"});
createSpatialNavigation({container:$("#series-index"),selector:".series-card>button:first-child,.series-row>summary"});
createSpatialNavigation({container:$("#videos"),selector:".video-open,.video-show>summary,.video-season>summary"});
const selectedLibraryKind = () => libraryState.selectedRecord()?.kind || "";
const selectedMetadataProvider = () =>
  libraryState.selectedRecord()?.metadata_provider || "";
const isVideoLibrary = () =>
  ["movies", "tv", "anime"].includes(selectedLibraryKind());
const isPlannedAudioLibrary = () =>
  ["audiobooks", "podcasts", "music"].includes(selectedLibraryKind());
const isDocumentLibrary = () =>
  ["documents", "vault"].includes(selectedLibraryKind());

const catalogAlphabet = createCatalogAlphabet({
  element: $("#alphabet"),
  onFilter: (bucket) => {
    activeBucket = bucket;
    renderAlphabet();
    $(`.letter[data-bucket="${CSS.escape(activeBucket)}"]`)?.focus();
    loadCurrentView();
  },
  onJump: (bucket) => {
    if (browseMode === "books") {
      bookCatalogue.jump(bucket);
      return;
    }
    activeBucket = bucket;
    renderAlphabet();
    loadCurrentView();
  },
});

function renderAlphabet() {
  const seriesNavigation = [..."#ABCDEFGHIJKLMNOPQRSTUVWXYZ"].map((bucket) => ({
    bucket,
  }));
  catalogAlphabet.configure({
    jump: !collectionMode,
    active: activeBucket,
    navigation:
      browseMode === "books" ? bookCatalogue.navigation() : seriesNavigation,
  });
}

const publicationCatalogues = createPublicationCatalogues({
  $, document, escapeHTML, requestJSON, createBoundedWindow, createContinuousPager,
  cards: { markup: bookMarkup, bookmarkIcon, installCoverFallbacks, releaseCovers },
  collections: collectionsController, libraryState,
  getBrowseMode: () => browseMode, getSeriesLayout: () => seriesLayout,
  getItemLayout: () => itemLayout, getActiveBucket: () => activeBucket,
  onNavigationChange: renderAlphabet,
  setCurrentBucket: bucket => catalogAlphabet.setCurrent(bucket),
});
({ books: bookCatalogue, series: seriesCatalogue, authors: authorCatalogue, continuing: continueCatalogue } = publicationCatalogues);

const loadCurrentView = createLibraryViewRouter({
  $, libraryState, mediaNavigator, videoLibrary, audioLibrary, deferredRoutes, collections: collectionsController,
  catalogues: publicationCatalogues,
  getBrowseMode: () => browseMode, isCollectionMode: () => collectionMode,
  isVideoLibrary, isPlannedAudioLibrary, isDocumentLibrary, selectedLibraryKind, selectedMetadataProvider,
});

createAlphabetPeek({ document, window });
createStatusToast({ element: $("#status"), window });
createLibraryMenu({ document, select: $("#filters") });
const searchToggle = $("#search-toggle");
const searchController = createSearchController({
  masthead: $(".masthead"),
  panel: $("#search-panel"),
  toggle: searchToggle,
  input: $("#search"),
  label: () => (isDocumentLibrary() ? "Search documents" : "Search books"),
  onSearch: loadCurrentView,
});
let shellLayout, catalogueToolbar;
const publicationDestinations = createPublicationDestinations({
  element: $("#publication-destinations"), gestureSurface: $("#library-view"),
  getBrowseMode: () => browseMode, getCollectionMode: () => collectionMode,
  onSelect: destination => {
    collectionMode = destination === "collections";
    if (!collectionMode) { browseMode = destination; activeBucket = ""; localStorage.setItem("bobobooks-browse-by", destination); }
    renderAlphabet(); catalogueToolbar?.render(); loadCurrentView(); window.dispatchEvent(new Event("bobobooks:place"));
  },
});
createThemeController({
  document,
  root: document.documentElement,
  toggle: $("#theme-toggle"),
  storage: localStorage,
  media: matchMedia("(prefers-color-scheme: dark)"),
});
let viewRoute;
const viewController = createAppViewController({
  $,
  mediaNavigator,
  searchController,
  searchToggle,
  hasLibraries: () => libraryState.visible().length > 0,
  openSettings: deferredRoutes.openSettings,
  loadLibrary: loadCurrentView,
  loadDashboard: () => {
    readingDashboard.load();
    videoLibrary.loadContinue?.();
    audioLibrary.loadContinue?.();
  },
  onViewChanged: () => { catalogueToolbar?.render(); viewRoute?.write(); },
  updateLayout: () => shellLayout.updateStickyMetrics(),
});
viewController.bind();
viewRoute = createViewRoute({
  window,
  getView: () => viewController.current(),
  getLibrary: libraryState.selected,
  hasLibrary: (id) => libraryState.visible().some((library) => library.id === id),
  showHome: () => viewController.show("dashboard"),
  showSettings: () => viewController.show("settings"),
  getPlace: () => ({ tab: collectionMode ? "collections" : browseMode, collection: collectionMode ? collectionsController.openId() : "", detail: collectionMode ? "" : (browseMode === "series" ? seriesCatalogue : browseMode === "authors" ? authorCatalogue : null)?.opened() || "" }),
  showLibrary: (id, place) => {
    collectionMode = place?.tab === "collections";
    if (place?.tab && !collectionMode) { browseMode = place.tab; localStorage.setItem("bobobooks-browse-by", place.tab); }
    collectionsController.openOnLoad(place?.collection); (place?.tab === "series" ? seriesCatalogue : authorCatalogue)?.openOnLoad(place?.tab === "series" || place?.tab === "authors" ? place.detail : "");
    libraryState.select(id);
    viewController.show("library");
  },
});

const editorMenu = createEditorMenu({ onChange: () => catalogueToolbar?.render() });
catalogueToolbar = createCatalogueToolbar({
  extraDestinations: editorMenu.entries,
  openSettings: () => viewController.show("settings"),
  openEditor: () => window.open("/editor", "_blank", "noopener"),
  reflowCollection: () => collectionsController.reflow(),
  $,
  $$,
  escapeHTML,
  libraryState,
  getCollectionMode: () => collectionMode,
  setCollectionMode: (value) => (collectionMode = value),
  getBrowseMode: () => browseMode,
  getSeriesLayout: () => seriesLayout,
  setSeriesLayout: (value) => (seriesLayout = value),
  getItemLayout: () => itemLayout,
  setItemLayout: (value) => (itemLayout = value),
  isVideoLibrary,
  isAudioLibrary: isPlannedAudioLibrary,
  isDocumentLibrary,
  isVaultLibrary: () => selectedLibraryKind() === "vault",
  renderAlphabet,
  loadCurrentView,
  getActiveView: () => viewController.current(),
  openHome: () => viewController.show("dashboard"),
  openLibrary: () => viewController.show("library"),
  onRendered: () => publicationDestinations.sync(),
});
catalogueToolbar.bind();
libraryLoader = createLibraryLoader({
  requestJSON,
  libraryVisibility,
  readingDashboard,
  videoLibrary,
  audioLibrary,
  libraryState,
  renderToolbar: () => catalogueToolbar.render(),
  renderAlphabet,
  isLibraryView: () => viewController.current() === "library",
  loadCurrentView,
  setStatus: (message) => ($("#status").textContent = message),
  onFirstRun: () => viewController.show("settings"),
  showProblem: (error, retry) => {
    const target = $("#app-problem");
    renderStatePanel(target, errorSpec(error, "your library"), { retry });
    target.hidden = false;
  },
  clearProblem: () => { $("#app-problem").hidden = true; },
});
$("#finished-toggle").onclick = () => readingDashboard.toggle();

bindPopupDismissal({
  document,
  podcastPanel: $("#podcast-manage"),
  podcastToggle: $("#podcast-manage-toggle"),
});
shellLayout = createShellLayout({
  window,
  root: document.documentElement,
  body: document.body,
  masthead: $(".masthead"),
  tools: $(".library-tools"),
  libraryView: $("#library-view"),
  ResizeObserver,
  onScroll: (top) => {
    if (collectionMode) return;
    if (browseMode === "books" && !$("#book-catalog").hidden) bookCatalogue.updateCurrentFromScroll(top);
    else if (browseMode === "authors" && !$("#series-index").hidden) authorCatalogue.updateCurrentFromScroll(top, bucket => catalogAlphabet.setCurrent(bucket));
    else if (browseMode === "series" && !$("#series-index").hidden) seriesCatalogue.updateCurrentFromScroll(top, bucket => catalogAlphabet.setCurrent(bucket));
  },
});

libraryLoader.load().then(() => viewRoute.restore());
registerServiceWorker();
const editorToggle = $("#editor-menu-toggle");
const editorToggleInput = editorToggle?.querySelector("input");
if (editorToggleInput) editorToggleInput.onchange = () => editorMenu.setShown(editorToggleInput.checked);
void editorAvailable(document, fetch).then((available) => {
  if (editorToggle) editorToggle.hidden = !available;
  if (editorToggleInput) editorToggleInput.checked = editorMenu.shown();
  editorMenu.setAvailable(available);
});
