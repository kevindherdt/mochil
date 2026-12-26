package jellyfinsource

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// SetFavorite marks one Jellyfin item as a favorite (POST) or removes it
// (DELETE) through the account's connection. The synthetic favorites views
// resolve like any other library, so an item can be un-favorited from them.
// Jellyfin's FavoriteItems endpoints return 200 (or 204); the new state is the
// requested one, and readers see it on the next Jellyfin query.
func (s *Service) SetFavorite(ctx context.Context, account, libraryID, itemID string, favorite bool) (bool, error) {
	connection, _, err := s.usableProgressConnection(account, libraryID)
	if err != nil {
		return false, err
	}
	itemID = strings.TrimSpace(itemID)
	if !validIdentifier(itemID) {
		return false, ErrNotFound
	}
	pathAndQuery := "/Users/" + url.PathEscape(connection.JellyfinUserID) +
		"/FavoriteItems/" + url.PathEscape(itemID)
	method := http.MethodDelete
	if favorite {
		method = http.MethodPost
	}
	if err := s.progressWrite(ctx, connection, method, pathAndQuery, nil); err != nil {
		return false, s.recordCatalogueFailure(account, connection.ID, err)
	}
	s.refreshViewsAfterFavorite(ctx, account, connection.ID)
	return favorite, nil
}

// refreshViewsAfterFavorite marks the connection's cached views stale and
// refreshes them so favorite counts and the synthetic Favorites libraries
// reflect the write immediately instead of waiting for the five-minute expiry.
// The favorite write already succeeded, so refresh failures are best-effort:
// the stale marker makes the next library list retry.
func (s *Service) refreshViewsAfterFavorite(ctx context.Context, account, connectionID string) {
	_ = s.store.MarkViewsStale(account, connectionID)
	key := unreachableKey(account, connectionID)
	s.catalogueMu.Lock()
	delete(s.lastViewsAttempt, key)
	s.catalogueMu.Unlock()
	s.refreshViewsOnce(ctx, account, connectionID)
}
