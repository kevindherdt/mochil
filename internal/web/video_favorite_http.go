package web

import (
	"net/http"
	"strings"

	"mochil/internal/jellyfinsource"
)

const maximumVideoFavoriteRequestBytes = 4 << 10

// apiVideoFavorite writes one Jellyfin favorite through the connection that
// owns the library: POST adds it, DELETE removes it. Local Mochil libraries
// have no favorite store and are rejected rather than answered with a fake
// success. The response echoes the state now held upstream.
func (m *multiServer) apiVideoFavorite(w http.ResponseWriter, r *http.Request) {
	favorite := false
	switch r.Method {
	case http.MethodPost:
		favorite = true
	case http.MethodDelete:
		favorite = false
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	var input struct {
		Library string `json:"library"`
		Item    string `json:"item"`
	}
	if decodeJSONRequest(w, r, maximumVideoFavoriteRequestBytes, &input, true) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid favorite request"})
		return
	}
	libraryID := strings.TrimSpace(input.Library)
	if !jellyfinsource.IsLibraryID(libraryID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Favorites are only supported for Jellyfin libraries"})
		return
	}
	if m.jellyfinSource == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Jellyfin connections require persistent reading state"})
		return
	}
	state, err := m.jellyfinSource.SetFavorite(r.Context(), m.readingAccount(r), libraryID, strings.TrimSpace(input.Item), favorite)
	if err != nil {
		m.writeJellyfinSourceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"favorite": state})
}
