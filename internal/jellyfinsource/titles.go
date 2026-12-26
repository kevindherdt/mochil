package jellyfinsource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// SubjectTitle resolves the display name for a remembered language choice from
// the server's own item data. A film subject is "film:<id>" in a movies library
// and a series subject is a Series id in a TV library. One minimal item lookup
// is made; unknown or wrong-kind items answer ErrNotFound. Failures do not mark
// the connection unreachable, because a display title must never disable
// playback.
func (s *Service) SubjectTitle(ctx context.Context, account, libraryID, subject string) (string, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return "", ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return "", err
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return "", ErrNotFound
	}
	itemID := subject
	film := false
	if rest, isFilm := strings.CutPrefix(subject, "film:"); isFilm {
		itemID, film = strings.TrimSpace(rest), true
	}
	if !validIdentifier(itemID) {
		return "", ErrNotFound
	}
	status, body, err := s.catalogueJSONStatus(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, "/Users/"+url.PathEscape(connection.JellyfinUserID)+"/Items/"+url.PathEscape(itemID))
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", ErrNotFound
	}
	if status < 200 || status >= 300 {
		return "", ErrBadResponse
	}
	var decoded itemDTO
	if json.Unmarshal(body, &decoded) != nil {
		return "", ErrBadResponse
	}
	if !strings.EqualFold(strings.TrimSpace(decoded.ID), itemID) {
		return "", ErrNotFound
	}
	if film {
		if library.Kind != "movies" || !strings.EqualFold(strings.TrimSpace(decoded.Type), "Movie") {
			return "", ErrNotFound
		}
	} else if library.Kind != "tv" || !strings.EqualFold(strings.TrimSpace(decoded.Type), "Series") {
		return "", ErrNotFound
	}
	return strings.TrimSpace(decoded.Name), nil
}
