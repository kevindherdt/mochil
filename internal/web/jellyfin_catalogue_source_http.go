package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"mochil/internal/jellyfinsource"
)

const (
	jellyfinPageDefault = 120
	jellyfinPageMaximum = 500
)

func parseJellyfinLimit(raw string) int {
	limit := jellyfinPageDefault
	if value, err := strconv.Atoi(raw); err == nil && value > 0 {
		limit = min(value, jellyfinPageMaximum)
	}
	return limit
}

func parseJellyfinOffset(raw string) int {
	if value, err := strconv.Atoi(raw); err == nil && value > 0 {
		return value
	}
	return 0
}

func (m *multiServer) writeJellyfinCatalogueError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, jellyfinsource.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	m.writeJellyfinSourceError(w, err)
}

func writeEmptyVideoPage(w http.ResponseWriter) {
	w.Header().Set("X-Total-Count", "0")
	writeJSON(w, http.StatusOK, []videoView{})
}

func (m *multiServer) jellyfinVideoViews(r *http.Request, account string, library jellyfinsource.Library, items []jellyfinsource.CatalogItem) []videoView {
	ios := isIOSVideoUserAgent(r.UserAgent())
	out := make([]videoView, 0, len(items))
	for _, item := range items {
		resolved := m.resolveVideoTracks(account, library.ID, item.Item)
		audioIndex := resolved.audioIndex
		if !resolved.hasAudio {
			audioIndex = item.DefaultAudioIndex()
		}
		streamURL := ""
		if !ios && item.BrowserDirectPlayable() {
			container := strings.ToLower(strings.TrimSpace(item.Item.Container))
			directAudioIndex := item.DefaultAudioIndex()
			// Direct play carries its own default audio only. When the chosen
			// language is another track and HLS is available, hand out the HLS
			// stream instead; a direct-only item keeps direct play.
			if resolved.hasAudio && audioIndex != directAudioIndex {
				// Converted stream carries the wanted audio; leave stream_url empty.
			} else {
				if resolved.hasAudio {
					audioIndex = directAudioIndex
				}
				streamURL = "/videos/" + url.PathEscape(library.ID) + "/" + url.PathEscape(item.ID) + "/stream." + container
			}
		}
		hlsURL := "/api/video-hls/" + url.PathEscape(library.ID) + "/" + url.PathEscape(item.ID) + "/" +
			strconv.Itoa(audioIndex) + "/index.m3u8"
		favorite := item.Favorite
		view := videoView{
			Item:          item.Item,
			LibraryName:   library.Name,
			LibraryKind:   library.Kind,
			StreamURL:     streamURL,
			HLSURL:        hlsURL,
			Progress:      item.Progress,
			ArtworkURL:    item.ArtworkURL,
			BackdropURL:   item.BackdropURL,
			Year:          item.Year,
			Overview:      item.Overview,
			Favorite:      &favorite,
			PreferenceKey: resolved.preferenceKey,
		}
		if resolved.hasAudio {
			index := audioIndex
			view.AudioTrackIndex = &index
		}
		if resolved.hasSubtitle {
			index := resolved.subtitleIndex
			view.SubtitleTrackIndex = &index
		}
		out = append(out, view)
	}
	return out
}

func (m *multiServer) apiJellyfinSourceVideos(w http.ResponseWriter, r *http.Request) {
	if m.jellyfinSource == nil {
		http.Error(w, "Unknown video library", http.StatusNotFound)
		return
	}
	values := r.URL.Query()
	account := m.readingAccount(r)
	library, ok := m.jellyfinSource.ResolveLibrary(account, values.Get("library"))
	if !ok {
		http.Error(w, "Unknown video library", http.StatusNotFound)
		return
	}
	if itemID := strings.TrimSpace(values.Get("item")); itemID != "" {
		sourceID := strings.TrimSpace(values.Get("source"))
		item, err := m.jellyfinSource.ItemForSource(r.Context(), account, library.ID, itemID, sourceID)
		if err != nil {
			m.writeJellyfinCatalogueError(w, r, err)
			return
		}
		views := m.jellyfinVideoViews(r, account, library, []jellyfinsource.CatalogItem{item})
		if len(item.Versions) > 1 {
			views[0].Versions = item.Versions
		}
		w.Header().Set("X-Total-Count", "1")
		writeJSON(w, http.StatusOK, views)
		return
	}
	limit := parseJellyfinLimit(values.Get("limit"))
	offset := parseJellyfinOffset(values.Get("offset"))
	query := strings.TrimSpace(values.Get("q"))
	other := values.Get("other") == "1"
	show := strings.TrimSpace(values.Get("show"))
	rawSeason := values.Get("season")
	season, seasonSet := 0, false
	if rawSeason != "" {
		if parsed, err := strconv.Atoi(rawSeason); err == nil && parsed >= 0 {
			season, seasonSet = parsed, true
		}
	}
	switch library.Kind {
	case "movies":
		// `other=1`, `show=` and `season=` are episode-only filters and answer
		// an empty page on a movies library.
		if other || show != "" || rawSeason != "" {
			writeEmptyVideoPage(w)
			return
		}
		page, err := m.jellyfinSource.Movies(r.Context(), account, library.ID, query, parseVideoPlayedFilter(values.Get("played")), limit, offset)
		if err != nil {
			m.writeJellyfinCatalogueError(w, r, err)
			return
		}
		w.Header().Set("X-Total-Count", strconv.Itoa(page.Total))
		writeJSON(w, http.StatusOK, m.jellyfinVideoViews(r, account, library, page.Items))
	case "tv":
		if other || show == "" {
			writeEmptyVideoPage(w)
			return
		}
		var seasonPointer *int
		if seasonSet {
			seasonPointer = &season
		}
		page, err := m.jellyfinSource.Episodes(r.Context(), account, library.ID, show, seasonPointer, query, limit, offset)
		if err != nil {
			m.writeJellyfinCatalogueError(w, r, err)
			return
		}
		w.Header().Set("X-Total-Count", strconv.Itoa(page.Total))
		writeJSON(w, http.StatusOK, m.jellyfinVideoViews(r, account, library, page.Items))
	default:
		http.Error(w, "Unknown video library", http.StatusNotFound)
	}
}

func (m *multiServer) apiJellyfinSourceShows(w http.ResponseWriter, r *http.Request) {
	if m.jellyfinSource == nil {
		http.Error(w, "Unknown episodic video library", http.StatusNotFound)
		return
	}
	values := r.URL.Query()
	account := m.readingAccount(r)
	library, ok := m.jellyfinSource.ResolveLibrary(account, values.Get("library"))
	if !ok || library.Kind != "tv" {
		http.Error(w, "Unknown episodic video library", http.StatusNotFound)
		return
	}
	limit := parseJellyfinLimit(values.Get("limit"))
	offset := parseJellyfinOffset(values.Get("offset"))
	page, err := m.jellyfinSource.Shows(r.Context(), account, library.ID, strings.TrimSpace(values.Get("q")), parseVideoPlayedFilter(values.Get("played")), limit, offset)
	if err != nil {
		m.writeJellyfinCatalogueError(w, r, err)
		return
	}
	out := make([]videoShowView, 0, len(page.Shows))
	for _, show := range page.Shows {
		seasons := make([]videoSeasonView, 0, len(show.Seasons))
		for _, season := range show.Seasons {
			seasons = append(seasons, videoSeasonView{Number: season.Number, Count: season.Count, ArtworkURL: season.ArtworkURL})
		}
		favorite := show.Favorite
		out = append(out, videoShowView{
			Name:            show.Name,
			SourceName:      show.SourceName,
			ItemID:          show.ItemID,
			Count:           show.Count,
			WatchedCount:    show.WatchedCount,
			InProgressCount: show.InProgressCount,
			Seasons:         seasons,
			ArtworkURL:      show.ArtworkURL,
			BackdropURL:     show.BackdropURL,
			Year:            show.Year,
			Overview:        show.Overview,
			Favorite:        &favorite,
		})
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(page.Total))
	writeJSON(w, http.StatusOK, out)
}

func (m *multiServer) jellyfinSourceArtworkHTTP(w http.ResponseWriter, r *http.Request, libraryID, itemID string) {
	if m.jellyfinSource == nil {
		http.NotFound(w, r)
		return
	}
	switch r.URL.Query().Get("scope") {
	case "", "show", "season":
	default:
		http.Error(w, "Unknown artwork scope", http.StatusBadRequest)
		return
	}
	kind := "poster"
	if r.URL.Query().Get("kind") == "backdrop" {
		kind = "backdrop"
	}
	artwork, err := m.jellyfinSource.Artwork(r.Context(), m.readingAccount(r), libraryID, itemID, kind)
	if err != nil {
		if errors.Is(err, jellyfinsource.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		m.writeJellyfinSourceError(w, err)
		return
	}
	guarded := newStallGuard(w)
	guarded.Header().Set("Content-Type", artwork.ContentType)
	guarded.Header().Set("Cache-Control", "private, max-age=86400")
	guarded.Header().Set("Content-Length", strconv.Itoa(len(artwork.Data)))
	if r.Method == http.MethodHead {
		guarded.WriteHeader(http.StatusOK)
		return
	}
	_, _ = writeAllChunked(guarded, artwork.Data)
}
