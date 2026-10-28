import { createAudioContinueRail } from "./audio-continue-rail.js?v=1";
import { createAudioItemView } from "./audio-item-view.js?v=7";
import { createAudioArtworkLoader } from "./audio-artwork-loader.js?v=3";
import { relativePublishedDate } from "./date-format.js?v=1";
import { mountAudioPlayer } from "./audio-player-template.js?v=3";
import { mountAudioLibrary } from "./audio-library-template.js?v=11";
import { lazyOnce, reportLoadFailure } from "./lazy-once.js?v=1";
import { loadFeatureStyles } from "./feature-style-loader.js?v=1";

// Home needs a bounded spoken-media rail, not the complete music catalogue and
// playback graph. Mount stable shell contracts up front and load the full
// controller only when playback or an audio shelf is actually requested.
export function createDeferredAudioController({ document, $, escapeHTML, requestJSON, isLibraryVisible, setNavigation }) {
  mountAudioPlayer(document);
  mountAudioLibrary(document);
  let controller;
  let generation = 0;
  const artworkLoader = createAudioArtworkLoader();
  const { row } = createAudioItemView({
    escapeHTML,
    relativePublishedDate,
    playlists: () => [],
    isFavorite: () => false,
    browse: () => "",
  });
  const artwork = (element, url) => {
    if (!element || !url) return;
    element.dataset.artwork = url;
    artworkLoader.load(element, url);
  };

  const ensure = lazyOnce(() =>
    Promise.all([
      loadFeatureStyles(document, ["/assets/audio-library.css?v=1", "/assets/audio-player.css?v=5", "/assets/music-discovery.css?v=4", "/assets/music-library.css?v=36"]),
      import("./audio-library.js?v=129"),
    ]).then(([, { createAudioLibrary }]) => {
      controller = createAudioLibrary({ document, $, escapeHTML, requestJSON, isLibraryVisible, setNavigation });
      return controller;
    }),
  );
  const failed = (error) => reportLoadFailure(document, "Audio", error);

  const continueRail = createAudioContinueRail({
    rail: $("#audio-reading-rail"),
    track: $("#audio-reading-track"),
    requestJSON,
    isLibraryVisible,
    row,
    artwork,
    onOpen: item => { void ensure().then(value => value.open(item)).catch(failed); },
  });

  return {
    load(...args) {
      const requestedGeneration = ++generation;
      void ensure().then(value => {
        if (requestedGeneration === generation) value.load(...args);
      }).catch(failed);
    },
    loadContinue: continueRail.load,
    abort() {
      generation += 1;
      controller?.abort();
    },
  };
}
