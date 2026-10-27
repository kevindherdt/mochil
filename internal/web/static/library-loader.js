export function createLibraryLoader({
  requestJSON,
  libraryVisibility,
  readingDashboard,
  videoLibrary,
  audioLibrary,
  libraryState,
  renderToolbar,
  renderAlphabet,
  isLibraryView,
  loadCurrentView,
  setStatus,
  onFirstRun = () => {},
  showProblem = () => {},
  clearProblem = () => {},
}) {
  function refreshDashboard() {
    readingDashboard.load();
    videoLibrary.loadContinue?.();
    audioLibrary.loadContinue?.();
  }

  function applyVisible(visibleLibraries) {
    libraryState.setVisible(visibleLibraries);
    libraryState.ensureVisible();
    renderToolbar();
    renderAlphabet();
    refreshDashboard();
    if (isLibraryView()) loadCurrentView();
  }

  async function load() {
    clearProblem();
    try {
      refreshDashboard();
      const result = await requestJSON("/api/libraries");
      libraryState.setAll(result.data);
      libraryState.setVisible(libraryVisibility.setLibraries(result.data));
      libraryState.initializeSelection();
      libraryState.ensureVisible();
      renderToolbar();
      renderAlphabet();
      if (result.data.length === 0) {
        onFirstRun();
        return;
      }
      if (isLibraryView()) await loadCurrentView();
    } catch (error) {
      if (libraryState.all().length === 0) {
        setStatus("");
        showProblem(error, load);
      } else setStatus(`Could not open the library: ${error.message}`);
    }
  }

  return { applyVisible, load };
}
