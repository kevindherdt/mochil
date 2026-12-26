package web

import (
	"errors"
	"net/http"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

// apiJellyfinVideoProgress branches the existing progress routes for a
// server-side Jellyfin library. Jellyfin UserData is the only source of truth:
// nothing is read from or written to Mochil's local ProgressStore.
func (m *multiServer) apiJellyfinVideoProgress(w http.ResponseWriter, r *http.Request, account, libraryID, itemID string) {
	if m.jellyfinSource == nil {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		progress, err := m.jellyfinSource.GetProgress(r.Context(), account, libraryID, itemID)
		if err != nil {
			m.writeJellyfinProgressError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, progress)
	case http.MethodPut:
		var value struct {
			video.Progress
			ExpectedRevision      *uint64 `json:"expected_revision"`
			ExplicitSeek          bool    `json:"explicit_seek"`
			ExpectedMediaRevision string  `json:"expected_media_revision"`
		}
		if decodeJSONRequest(w, r, 16<<10, &value, false) != nil {
			http.Error(w, "Invalid video progress", http.StatusBadRequest)
			return
		}
		progress, err := m.jellyfinSource.SaveProgress(r.Context(), account, libraryID, itemID, jellyfinsource.ProgressInput{
			PositionSeconds:       value.Position,
			DurationSeconds:       value.Duration,
			Finished:              value.Finished,
			ExplicitSeek:          value.ExplicitSeek,
			ExpectedMediaRevision: value.ExpectedMediaRevision,
		})
		if err != nil {
			if errors.Is(err, video.ErrProgressConflict) {
				// Same body the local store's 409 produces: the web player and
				// connected Android inspect the status and re-read.
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			m.writeJellyfinProgressError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, progress)
	case http.MethodPatch, http.MethodPost:
		var value struct {
			Finished  *bool `json:"finished"`
			Dismissed *bool `json:"dismissed"`
		}
		if decodeJSONRequest(w, r, 4096, &value, false) != nil || value.Finished == nil && value.Dismissed == nil {
			http.Error(w, "Invalid video progress status", http.StatusBadRequest)
			return
		}
		progress, err := m.jellyfinSource.PatchProgress(r.Context(), account, libraryID, itemID, value.Finished, value.Dismissed)
		if err != nil {
			m.writeJellyfinProgressError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, progress)
	case http.MethodDelete:
		progress, err := m.jellyfinSource.DeleteProgress(r.Context(), account, libraryID, itemID)
		if err != nil {
			m.writeJellyfinProgressError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, progress)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (m *multiServer) writeJellyfinProgressError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, jellyfinsource.ErrMediaChanged):
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{
			"error": "This video file changed. Reopen it before syncing progress.",
			"code":  "video_media_changed",
		})
	case errors.Is(err, jellyfinsource.ErrInvalidProgress):
		http.Error(w, "Invalid video progress", http.StatusBadRequest)
	case errors.Is(err, jellyfinsource.ErrNotFound):
		http.NotFound(w, r)
	default:
		m.writeJellyfinSourceError(w, err)
	}
}

func (m *multiServer) videoProgressViews(account string, progressItems []video.Progress, continueOnly bool, limit int) []videoView {
	items := make([]videoView, 0, min(limit, len(progressItems)))
	for _, progress := range progressItems {
		if continueOnly && (progress.Finished || progress.Dismissed || progress.Position <= 0 || progress.Duration > 0 && progress.Position/progress.Duration >= .95) {
			continue
		}
		library, ok := m.library(progress.LibraryID)
		if !ok || library.Video == nil {
			continue
		}
		item, ok := library.Video.Item(progress.ItemID)
		if ok {
			items = append(items, m.videoView(account, library, item))
			if continueOnly && len(items) == limit {
				break
			}
		}
	}
	return items
}

// appendJellyfinResumeViews adds Jellyfin resume rows after the local Mochil
// rows in existing order, deduping by (library_id, item_id) and capping at
// limit. A Jellyfin failure never removes or reorders the local rows.
func (m *multiServer) appendJellyfinResumeViews(r *http.Request, account string, existing []videoView, limit int) []videoView {
	if m.jellyfinSource == nil || len(existing) >= limit {
		return existing
	}
	seen := make(map[string]bool, len(existing))
	for _, view := range existing {
		seen[view.LibraryID+"\x00"+view.ID] = true
	}
	entries := m.jellyfinSource.Resume(r.Context(), account, limit-len(existing))
	out := existing
	for _, entry := range entries {
		if len(out) >= limit {
			break
		}
		key := entry.Library.ID + "\x00" + entry.Item.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		converted := m.jellyfinVideoViews(r, account, entry.Library, []jellyfinsource.CatalogItem{entry.Item})
		if len(converted) == 1 {
			out = append(out, converted[0])
		}
	}
	return out
}
