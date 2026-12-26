package web

import (
	"context"
	"net/http"
	"strings"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

func (m *multiServer) knownPreferenceLibrary(account, library string) bool {
	if _, ok := m.library(library); ok {
		return true
	}
	if m.jellyfinSource == nil || !jellyfinsource.IsLibraryID(library) {
		return false
	}
	_, ok := m.jellyfinSource.ResolveLibrary(account, library)
	return ok
}

// videoPreferenceTitle resolves a display title for a remembered choice from
// the library's own catalogue rather than trusting the request.
func (m *multiServer) videoPreferenceTitle(ctx context.Context, account, libraryID, subject string) string {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return ""
	}
	if library, ok := m.library(libraryID); ok && library.Video != nil {
		return library.Video.SubjectTitle(subject)
	}
	if m.jellyfinSource != nil && jellyfinsource.IsLibraryID(libraryID) {
		if title, err := m.jellyfinSource.SubjectTitle(ctx, account, libraryID, subject); err == nil {
			return title
		}
	}
	return ""
}

// rememberedVideoPreferences lists the account's choices, filling titles for
// entries stored before titles were kept (or looked up cheaply when possible).
func (m *multiServer) rememberedVideoPreferences(ctx context.Context, account string) []video.RememberedPreference {
	shows := m.videoPreferences.Remembered(account)
	for index := range shows {
		if strings.TrimSpace(shows[index].Title) != "" {
			continue
		}
		if title := m.videoPreferenceTitle(ctx, account, shows[index].Library, shows[index].Show); title != "" {
			shows[index].Title = title
		}
	}
	return shows
}

// apiVideoPreferences serves the signed-in account's own languages and its
// remembered show/film choices. Server-wide defaults stay in /api/settings.
func (m *multiServer) apiVideoPreferences(w http.ResponseWriter, r *http.Request) {
	if m.videoPreferences == nil {
		http.Error(w, "Video preferences are unavailable", http.StatusNotFound)
		return
	}
	account := m.readingAccount(r)
	library := strings.TrimSpace(r.URL.Query().Get("library"))
	show := strings.TrimSpace(r.URL.Query().Get("show"))
	if library != "" && !m.knownPreferenceLibrary(account, library) {
		http.Error(w, "Unknown library", http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if library == "" {
			writeJSON(w, http.StatusOK, map[string]any{
				"defaults": m.videoPreferences.AccountDefaults(account),
				"shows":    m.rememberedVideoPreferences(r.Context(), account),
			})
			return
		}
		effective, override := m.videoPreferences.Effective(account, library, show)
		if show == "" {
			writeJSON(w, http.StatusOK, map[string]any{
				"effective": effective,
				"override":  override,
				"defaults":  m.videoPreferences.AccountDefaults(account),
				"shows":     m.rememberedVideoPreferences(r.Context(), account),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"effective": effective, "override": override})
	case http.MethodPut:
		var patch video.PreferencePatch
		if err := decodeJSONRequest(w, r, 4096, &patch, false); err != nil || patch.AudioLanguage == nil && patch.SubtitleLanguage == nil {
			http.Error(w, "Invalid preferences", http.StatusBadRequest)
			return
		}
		if library == "" {
			if err := m.videoPreferences.SetDefaults(account, patch); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"defaults": m.videoPreferences.AccountDefaults(account)})
			return
		}
		if show == "" {
			http.Error(w, "show is required", http.StatusBadRequest)
			return
		}
		if title := m.videoPreferenceTitle(r.Context(), account, library, show); title != "" {
			patch.Title = title
		}
		if err := m.videoPreferences.SetPick(account, library, show, patch); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		effective, override := m.videoPreferences.Effective(account, library, show)
		writeJSON(w, http.StatusOK, map[string]any{
			"effective": effective,
			"override":  override,
			"defaults":  m.videoPreferences.AccountDefaults(account),
		})
	case http.MethodDelete:
		if err := m.videoPreferences.Forget(account, library, show); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
