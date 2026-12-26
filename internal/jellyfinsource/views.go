package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// LibraryIDPrefix namespaces server-side Jellyfin libraries. It is never
	// the Android client's on-device `jellyfin:` prefix.
	LibraryIDPrefix = "jellyfin-srv:"

	viewsStaleAfter = 5 * time.Minute
	// viewsRetryDelay keeps a failed background refresh from retrying on every
	// /api/libraries request; the cached views keep serving meanwhile.
	viewsRetryDelay = time.Minute

	// FavoriteMoviesViewID and FavoriteShowsViewID name the two synthetic
	// views per connection backed by Jellyfin's Filters=IsFavorite query.
	// Jellyfin view ids are 32-hex strings, so these cannot collide.
	FavoriteMoviesViewID = "favorites-movies"
	FavoriteShowsViewID  = "favorites-shows"
)

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func validIdentifier(value string) bool {
	return identifierPattern.MatchString(value)
}

// Library is one exposed Jellyfin view, namespaced for Mochil clients.
type Library struct {
	ID           string
	ConnectionID string
	// ConnectionName is the connection's display name for grouping its views
	// into one shelf in clients; blank names fall back to "Jellyfin".
	ConnectionName string
	ViewID         string
	Name           string
	Kind           string
	// Inferred is true when the view had no CollectionType and Kind was
	// inferred from its items, so clients can present it as loose files
	// instead of a typed movie/TV view.
	Inferred bool
	// Favorites is true for the synthetic Favorite movies / Favorite shows
	// libraries backed by Jellyfin's Filters=IsFavorite query.
	Favorites bool
	Count     int
}

// connectionDisplayName is the client-visible label for a connection's group
// of views. A connection without a name (older or hand-edited records) still
// needs a shelf label, so it falls back to the product-independent server word.
func connectionDisplayName(connection Connection) string {
	if name := strings.TrimSpace(connection.Name); name != "" {
		return name
	}
	return "Jellyfin"
}

// LibraryID builds the namespaced library id.
func LibraryID(connectionID, viewID string) string {
	return LibraryIDPrefix + connectionID + ":" + viewID
}

// IsLibraryID reports whether an id belongs to a server-side Jellyfin library.
func IsLibraryID(id string) bool {
	return strings.HasPrefix(id, LibraryIDPrefix)
}

// collectionTypeKind maps an explicit Jellyfin CollectionType to the existing
// Mochil library kind. Only movies and tvshows are exposed; everything else
// (music, books, boxsets, mixed, photos) is hidden and counted in settings.
func collectionTypeKind(collectionType string) string {
	switch strings.ToLower(strings.TrimSpace(collectionType)) {
	case "movies":
		return "movies"
	case "tvshows":
		return "tv"
	default:
		return ""
	}
}

// viewKind resolves the Mochil library kind for a cached view. Typed views use
// their CollectionType; untyped views use the kind inferred when their items
// were probed during the last views refresh.
func viewKind(view View) string {
	if strings.TrimSpace(view.CollectionType) != "" {
		return collectionTypeKind(view.CollectionType)
	}
	switch strings.ToLower(strings.TrimSpace(view.InferredKind)) {
	case "movies":
		return "movies"
	case "tv":
		return "tv"
	default:
		return ""
	}
}

// viewUnsupported reports whether a view carries a CollectionType Mochil does
// not expose. Untyped folders are not libraries rather than unsupported views.
func viewUnsupported(view View) bool {
	collectionType := strings.ToLower(strings.TrimSpace(view.CollectionType))
	return collectionType != "" && collectionTypeKind(collectionType) == ""
}

func viewNeedsKindInference(view View) bool {
	return strings.TrimSpace(view.CollectionType) == "" && viewKind(view) == ""
}

// viewInferred reports whether the view's kind came from probing an untyped
// folder rather than from an explicit CollectionType.
func viewInferred(view View) bool {
	return strings.TrimSpace(view.CollectionType) == "" && strings.TrimSpace(view.InferredKind) != ""
}

type viewsResponse struct {
	Items []viewDTO `json:"Items"`
}

type viewDTO struct {
	ID                 string `json:"Id"`
	Name               string `json:"Name"`
	CollectionType     string `json:"CollectionType"`
	RecursiveItemCount *int   `json:"RecursiveItemCount"`
	ChildCount         *int   `json:"ChildCount"`
}

type itemCountResponse struct {
	TotalRecordCount *int `json:"TotalRecordCount"`
}

// viewsCache is one GET /Users/{uid}/Views refresh together with the
// favorite-item counts probed at the same cadence.
type viewsCache struct {
	Views          []View
	FavoriteMovies int
	FavoriteShows  int
}

// favoriteLibrary builds the synthetic library for a favorites view id.
func favoriteLibrary(connection Connection, viewID string) Library {
	name, kind, count := "Favorite movies", "movies", connection.FavoriteMovies
	if viewID == FavoriteShowsViewID {
		name, kind, count = "Favorite shows", "tv", connection.FavoriteShows
	}
	return Library{
		ID:             LibraryID(connection.ID, viewID),
		ConnectionID:   connection.ID,
		ConnectionName: connectionDisplayName(connection),
		ViewID:         viewID,
		Name:           name,
		Kind:           kind,
		Favorites:      true,
		Count:          count,
	}
}

// favoriteLibraryFor resolves a synthetic favorites view id only when the
// connection actually has favorites, so an empty favorites set stays hidden.
func favoriteLibraryFor(connection Connection, viewID string) (Library, bool) {
	switch viewID {
	case FavoriteMoviesViewID:
		if connection.FavoriteMovies <= 0 {
			return Library{}, false
		}
	case FavoriteShowsViewID:
		if connection.FavoriteShows <= 0 {
			return Library{}, false
		}
	default:
		return Library{}, false
	}
	return favoriteLibrary(connection, viewID), true
}

// viewCountFromFields returns a trustworthy RecursiveItemCount/ChildCount. A
// zero (or negative) count from a bridge is unknown, not an empty view, so it
// falls through to the count probe.
func viewCountFromFields(view viewDTO) (int, bool) {
	for _, field := range []*int{view.RecursiveItemCount, view.ChildCount} {
		if field != nil && *field > 0 {
			return *field, true
		}
	}
	return 0, false
}

// fetchViews reads GET /Users/{uid}/Views and fills counts. Views that already
// carry a positive RecursiveItemCount/ChildCount need no extra request;
// supported views with a zero or missing count get a single Limit=1 count
// probe during refresh. Untyped views are classified by probing Movie and
// Series counts; folders with neither are ignored instead of stored.
func (s *Service) fetchViews(ctx context.Context, account, connectionID, base, deviceID, token, userID string) (viewsCache, error) {
	if !validIdentifier(userID) {
		return viewsCache{}, ErrUpstreamResponse
	}
	body, err := s.catalogueJSON(ctx, account, connectionID, base, deviceID, token, http.MethodGet,
		"/Users/"+url.PathEscape(userID)+"/Views")
	if err != nil {
		return viewsCache{}, err
	}
	var decoded viewsResponse
	if json.Unmarshal(body, &decoded) != nil {
		return viewsCache{}, ErrUpstreamResponse
	}
	views := make([]View, 0, len(decoded.Items))
	for _, item := range decoded.Items {
		id := strings.TrimSpace(item.ID)
		if !validIdentifier(id) {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = id
		}
		collectionType := strings.ToLower(strings.TrimSpace(item.CollectionType))
		view := View{
			ID:             id,
			Name:           name,
			CollectionType: collectionType,
		}
		if collectionType == "" {
			movies, probeErr := s.probeItemCount(ctx, account, connectionID, base, deviceID, token, userID, id, "Movie")
			if probeErr != nil {
				return viewsCache{}, probeErr
			}
			series, probeErr := s.probeItemCount(ctx, account, connectionID, base, deviceID, token, userID, id, "Series")
			if probeErr != nil {
				return viewsCache{}, probeErr
			}
			switch {
			case series > 0 && series >= movies:
				view.InferredKind = "tv"
				view.Count = series
			case movies > 0:
				view.InferredKind = "movies"
				view.Count = movies
			default:
				// An empty untyped folder is not a library, and not an
				// unsupported one either.
				continue
			}
			if count, ok := viewCountFromFields(item); ok {
				view.Count = count
			}
			views = append(views, view)
			continue
		}
		if collectionTypeKind(collectionType) != "" {
			if count, ok := viewCountFromFields(item); ok {
				view.Count = count
			} else {
				count, probeErr := s.probeViewCount(ctx, account, connectionID, base, deviceID, token, userID, id, collectionType)
				if probeErr != nil {
					return viewsCache{}, probeErr
				}
				view.Count = count
			}
		}
		views = append(views, view)
	}
	favoriteMovies, err := s.probeFavoriteCount(ctx, account, connectionID, base, deviceID, token, userID, "Movie")
	if err != nil {
		return viewsCache{}, err
	}
	favoriteShows, err := s.probeFavoriteCount(ctx, account, connectionID, base, deviceID, token, userID, "Series")
	if err != nil {
		return viewsCache{}, err
	}
	return viewsCache{Views: views, FavoriteMovies: favoriteMovies, FavoriteShows: favoriteShows}, nil
}

// probeFavoriteCount asks for one Jellyfin favorite item of the given type so
// the server reports TotalRecordCount without walking the favorites list.
func (s *Service) probeFavoriteCount(ctx context.Context, account, connectionID, base, deviceID, token, userID, itemType string) (int, error) {
	query := "Filters=IsFavorite&Recursive=true&IncludeItemTypes=" + itemType +
		"&Limit=1&StartIndex=0"
	body, err := s.catalogueJSON(ctx, account, connectionID, base, deviceID, token, http.MethodGet,
		"/Users/"+url.PathEscape(userID)+"/Items?"+query)
	if err != nil {
		return 0, err
	}
	var decoded itemCountResponse
	if json.Unmarshal(body, &decoded) != nil || decoded.TotalRecordCount == nil || *decoded.TotalRecordCount < 0 {
		return 0, ErrUpstreamResponse
	}
	return *decoded.TotalRecordCount, nil
}

// probeViewCount asks for a single item so Jellyfin reports TotalRecordCount
// for a typed view.
func (s *Service) probeViewCount(ctx context.Context, account, connectionID, base, deviceID, token, userID, viewID, collectionType string) (int, error) {
	include := "Movie"
	if collectionType == "tvshows" {
		include = "Series"
	}
	return s.probeItemCount(ctx, account, connectionID, base, deviceID, token, userID, viewID, include)
}

func (s *Service) probeItemCount(ctx context.Context, account, connectionID, base, deviceID, token, userID, viewID, itemType string) (int, error) {
	query := "ParentId=" + url.QueryEscape(viewID) +
		"&Recursive=true&IncludeItemTypes=" + itemType +
		"&Limit=1&StartIndex=0"
	body, err := s.catalogueJSON(ctx, account, connectionID, base, deviceID, token, http.MethodGet,
		"/Users/"+url.PathEscape(userID)+"/Items?"+query)
	if err != nil {
		return 0, err
	}
	var decoded itemCountResponse
	if json.Unmarshal(body, &decoded) != nil || decoded.TotalRecordCount == nil || *decoded.TotalRecordCount < 0 {
		return 0, ErrUpstreamResponse
	}
	return *decoded.TotalRecordCount, nil
}

func (s *Service) viewsStale(connection Connection, now time.Time) bool {
	if connection.ViewsUpdatedAt.IsZero() || now.Sub(connection.ViewsUpdatedAt) > viewsStaleAfter {
		return true
	}
	// An untyped view cached before kind inference existed (or with an
	// empty inferred kind) must be re-inferred now, not in five minutes.
	for _, view := range connection.Views {
		if viewNeedsKindInference(view) {
			return true
		}
	}
	return false
}

// Libraries returns the account's supported cached views in creation order,
// then server order. It never blocks on Jellyfin: a stale connection schedules
// one background refresh.
func (s *Service) Libraries(account string) []Library {
	connections := s.store.ListConnections(account)
	now := s.now()
	out := make([]Library, 0)
	for _, connection := range connections {
		if s.viewsStale(connection, now) && !connection.NeedsReauth {
			s.scheduleViewsRefresh(account, connection.ID)
		}
		connectionName := connectionDisplayName(connection)
		for _, view := range connection.Views {
			kind := viewKind(view)
			if kind == "" || !validIdentifier(view.ID) {
				continue
			}
			name := strings.TrimSpace(view.Name)
			if name == "" {
				name = view.ID
			}
			out = append(out, Library{
				ID:             LibraryID(connection.ID, view.ID),
				ConnectionID:   connection.ID,
				ConnectionName: connectionName,
				ViewID:         view.ID,
				Name:           name,
				Kind:           kind,
				Inferred:       viewInferred(view),
				Count:          view.Count,
			})
		}
		for _, viewID := range []string{FavoriteMoviesViewID, FavoriteShowsViewID} {
			if favorites, ok := favoriteLibraryFor(connection, viewID); ok {
				out = append(out, favorites)
			}
		}
	}
	return out
}

// ResolveLibrary parses a namespaced library id and verifies it belongs to the
// account's stored connection and supported cached view.
func (s *Service) ResolveLibrary(account, libraryID string) (Library, bool) {
	_, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return Library{}, false
	}
	return library, true
}

func (s *Service) resolveLibrary(account, libraryID string) (Connection, Library, bool) {
	if !IsLibraryID(libraryID) {
		return Connection{}, Library{}, false
	}
	rest := strings.TrimPrefix(libraryID, LibraryIDPrefix)
	connectionID, viewID, found := strings.Cut(rest, ":")
	if !found || strings.Contains(viewID, ":") || !validIdentifier(connectionID) || !validIdentifier(viewID) {
		return Connection{}, Library{}, false
	}
	connection, ok := s.store.Get(account, connectionID)
	if !ok {
		return Connection{}, Library{}, false
	}
	if favorites, ok := favoriteLibraryFor(connection, viewID); ok {
		return connection, favorites, true
	}
	for _, view := range connection.Views {
		if view.ID != viewID {
			continue
		}
		kind := viewKind(view)
		if kind == "" {
			return Connection{}, Library{}, false
		}
		name := strings.TrimSpace(view.Name)
		if name == "" {
			name = view.ID
		}
		return connection, Library{
			ID:             LibraryID(connection.ID, view.ID),
			ConnectionID:   connection.ID,
			ConnectionName: connectionDisplayName(connection),
			ViewID:         view.ID,
			Name:           name,
			Kind:           kind,
			Inferred:       viewInferred(view),
			Count:          view.Count,
		}, true
	}
	return Connection{}, Library{}, false
}

func (s *Service) scheduleViewsRefresh(account, connectionID string) {
	key := unreachableKey(account, connectionID)
	now := s.now()
	s.catalogueMu.Lock()
	if s.refreshingViews[key] {
		s.catalogueMu.Unlock()
		return
	}
	if last, ok := s.lastViewsAttempt[key]; ok && now.Sub(last) < viewsRetryDelay {
		s.catalogueMu.Unlock()
		return
	}
	s.lastViewsAttempt[key] = now
	s.refreshingViews[key] = true
	s.catalogueMu.Unlock()

	go func() {
		defer func() {
			s.catalogueMu.Lock()
			delete(s.refreshingViews, key)
			s.catalogueMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		s.refreshViewsOnce(ctx, account, connectionID)
	}()
}

// refreshViewsOnce performs one cached-views refresh. Failures keep the stored
// views and record reauth or unreachable state. A per-connection lock keeps a
// favorite-triggered refresh and a scheduled refresh from overwriting each
// other out of order.
func (s *Service) refreshViewsOnce(ctx context.Context, account, connectionID string) {
	release, err := s.viewsRefreshLocks.acquire(ctx, unreachableKey(account, connectionID), 1)
	if err != nil {
		return
	}
	defer release()
	record, found := s.store.Get(account, connectionID)
	if !found || record.NeedsReauth {
		return
	}
	if strings.TrimSpace(record.AccessToken) == "" {
		_ = s.store.SetNeedsReauth(account, connectionID, true)
		return
	}
	cache, err := s.fetchViews(ctx, account, connectionID, record.ServerURL, record.DeviceID, record.AccessToken, record.JellyfinUserID)
	if err != nil {
		if isUpstreamAuth(err) {
			_ = s.store.SetNeedsReauth(account, connectionID, true)
		} else {
			s.store.SetUnreachable(account, connectionID, true)
		}
		return
	}
	_, _ = s.store.SetViews(account, connectionID, cache.Views, cache.FavoriteMovies, cache.FavoriteShows, s.now().UTC())
}

func isUpstreamAuth(err error) bool {
	return errors.Is(err, ErrUpstreamAuth)
}

// parsePageClamps applies the Jellyfin page defaults: 120 per page, never more
// than 500, and a non-negative start index.
func normalizePage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 120
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
