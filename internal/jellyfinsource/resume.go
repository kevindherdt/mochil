package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ResumeEntry is one Jellyfin resume row together with the library it belongs
// to, so the web layer can build the same videoView shape as catalogue rows.
type ResumeEntry struct {
	Library Library
	Item    CatalogItem
}

func resumePath(userID, viewID string, limit int) string {
	return "/Users/" + url.PathEscape(userID) + "/Items/Resume?ParentId=" + url.QueryEscape(viewID) +
		"&MediaTypes=Video&Limit=" + strconv.Itoa(limit)
}

// Resume reads the Jellyfin resume rows for every supported view of every
// connection, in connection creation order and server view order. It filters
// to 0 < position < 95%, dedupes by (library_id, item_id) and caps at limit.
// A failed or 401 view is skipped: local Mochil rows are never broken by a
// Jellyfin failure. Each Jellyfin 401/403 marks that connection as needing
// re-auth; unreachable/other failures mark it unreachable for settings.
func (s *Service) Resume(ctx context.Context, account string, limit int) []ResumeEntry {
	if limit <= 0 {
		return nil
	}
	entries := make([]ResumeEntry, 0, limit)
	seen := map[string]bool{}
	for _, connection := range s.store.ListConnections(account) {
		if len(entries) >= limit {
			break
		}
		if err := s.ensureUsableConnection(account, connection); err != nil {
			continue
		}
		for _, view := range connection.Views {
			if len(entries) >= limit {
				break
			}
			kind := viewKind(view)
			if kind == "" || !validIdentifier(view.ID) {
				continue
			}
			name := strings.TrimSpace(view.Name)
			if name == "" {
				name = view.ID
			}
			library := Library{
				ID:           LibraryID(connection.ID, view.ID),
				ConnectionID: connection.ID,
				ViewID:       view.ID,
				Name:         name,
				Kind:         kind,
				Inferred:     viewInferred(view),
				Count:        view.Count,
			}
			need := limit - len(entries)
			body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
				http.MethodGet, resumePath(connection.JellyfinUserID, view.ID, need))
			if err != nil {
				_ = s.recordCatalogueFailure(account, connection.ID, err)
				if errors.Is(err, ErrUpstreamAuth) {
					break
				}
				continue
			}
			var decoded itemsResponse
			if json.Unmarshal(body, &decoded) != nil {
				s.markCatalogueFailure(account, connection.ID, ErrUpstreamResponse)
				continue
			}
			for _, item := range decoded.Items {
				if len(entries) >= limit {
					break
				}
				id := strings.TrimSpace(item.ID)
				if !validIdentifier(id) {
					continue
				}
				key := library.ID + "\x00" + id
				if seen[key] {
					continue
				}
				episode := strings.EqualFold(strings.TrimSpace(item.Type), "Episode") || strings.TrimSpace(item.SeriesID) != ""
				seriesID := ""
				if episode {
					seriesID = strings.TrimSpace(item.SeriesID)
				}
				mapped := mapCatalogItem(item, library, seriesID, episode)
				progress := mapped.Progress
				if progress == nil || progress.Position <= 0 || progress.Duration <= 0 ||
					progress.Position/progress.Duration >= .95 {
					continue
				}
				seen[key] = true
				entries = append(entries, ResumeEntry{Library: library, Item: mapped})
			}
		}
	}
	return entries
}
