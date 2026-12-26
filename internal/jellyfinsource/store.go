// Package jellyfinsource talks to an external Jellyfin server on behalf of a
// Mochil account. It is deliberately separate from internal/jellyfin, which is
// the dependency-free reverse-compatibility DTO package.
package jellyfinsource

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"mochil/internal/statefile"
)

const (
	// MaximumConnectionsPerAccount bounds one account's server list.
	MaximumConnectionsPerAccount = 8
	maximumStateBytes            = 1 << 20
	maximumNameRunes             = 80
)

var (
	ErrInvalidURL             = errors.New("Enter the Jellyfin server address, starting with http:// or https://.")
	ErrInvalidURLAuthority    = errors.New("Use a Jellyfin address without credentials, a query or a fragment.")
	ErrInvalidName            = errors.New("Enter a name of up to 80 characters for this Jellyfin connection.")
	ErrMissingCredentials     = errors.New("Enter your Jellyfin username and password.")
	ErrLimit                  = errors.New("This account already has 8 Jellyfin connections; remove one before adding another.")
	ErrNotFound               = errors.New("Jellyfin connection not found.")
	ErrStore                  = errors.New("Could not save Jellyfin connections.")
	errInvalidStoredState     = errors.New("invalid Jellyfin connection state")
	errUnsupportedStateFormat = errors.New("unsupported Jellyfin connection state version")
)

// Status is the summary state shown in settings.
type Status string

const (
	StatusConnected   Status = "connected"
	StatusReauth      Status = "reauth"
	StatusUnreachable Status = "unreachable"
)

// View is a Jellyfin user view cached from GET /Users/{uid}/Views together
// with the item count shown in the library rail. InferredKind records the
// kind derived for a view whose CollectionType is empty; it is omitted for
// typed views and older store files remain readable.
type View struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CollectionType string `json:"collection_type"`
	InferredKind   string `json:"inferred_kind,omitempty"`
	Count          int    `json:"count"`
}

// Connection is one Jellyfin server/user sign-in owned by a Mochil account.
// AccessToken is persisted in the 0600 store file and never returned by an API.
type Connection struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	ServerURL        string    `json:"server_url"`
	JellyfinUserID   string    `json:"jellyfin_user_id"`
	JellyfinUserName string    `json:"jellyfin_user_name"`
	DeviceID         string    `json:"device_id"`
	AccessToken      string    `json:"access_token"`
	NeedsReauth      bool      `json:"needs_reauth"`
	CreatedAt        time.Time `json:"created_at"`
	LastVerifiedAt   time.Time `json:"last_verified_at"`
	Views            []View    `json:"views"`
	ViewsUpdatedAt   time.Time `json:"views_updated_at,omitempty"`
	// FavoriteMovies/FavoriteShows cache the TotalRecordCount of Jellyfin's
	// Filters=IsFavorite items for the synthetic favorite libraries; zero
	// hides that favorite library. Older store files omit both.
	FavoriteMovies int `json:"favorite_movies,omitempty"`
	FavoriteShows  int `json:"favorite_shows,omitempty"`
}

// Summary is the only shape returned to browsers: no token, device id or user id.
type Summary struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	ServerURL            string    `json:"server_url"`
	JellyfinUserName     string    `json:"jellyfin_user_name"`
	Status               Status    `json:"status"`
	UnsupportedViewCount int       `json:"unsupported_view_count"`
	CreatedAt            time.Time `json:"created_at"`
	LastVerifiedAt       time.Time `json:"last_verified_at"`
}

type connectionFile struct {
	Version  int                     `json:"version"`
	Accounts map[string][]Connection `json:"accounts"`
}

// Store persists all accounts' Jellyfin connections in one versioned JSON file.
type Store struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
	data connectionFile
	// unreachable is process-local health from the last refresh attempt; it is
	// deliberately not persisted (a restart retries the saved token normally).
	unreachable map[string]bool
}

// Open reads the connection store, creating an empty one when the file does
// not exist yet.
func Open(path string) (*Store, error) {
	store := &Store{
		path:        path,
		now:         time.Now,
		data:        connectionFile{Version: 1, Accounts: map[string][]Connection{}},
		unreachable: map[string]bool{},
	}
	if path != "" {
		if err := statefile.DecodeJSON(path, maximumStateBytes, &store.data); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %v", errInvalidStoredState, err)
		}
	}
	if store.data.Version != 1 {
		return nil, fmt.Errorf("%w: %d", errUnsupportedStateFormat, store.data.Version)
	}
	if store.data.Accounts == nil {
		store.data.Accounts = map[string][]Connection{}
	}
	for account, connections := range store.data.Accounts {
		for index := range connections {
			if connections[index].Views == nil {
				connections[index].Views = []View{}
			}
		}
		store.data.Accounts[account] = connections
	}
	return store, nil
}

func cloneConnection(connection Connection) Connection {
	connection.Views = append([]View{}, connection.Views...)
	return connection
}

func unreachableKey(account, id string) string { return account + "\x00" + id }

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	return statefile.WriteJSONBounded(s.path, s.data, maximumStateBytes, statefile.WriteOptions{
		Prefix:   ".jellyfin-connections-*",
		DirPerm:  0o750,
		FilePerm: 0o600,
		Indent:   "  ",
	})
}

func (s *Store) summaryLocked(account string, connection Connection) Summary {
	status := StatusConnected
	switch {
	case connection.NeedsReauth:
		status = StatusReauth
	case s.unreachable[unreachableKey(account, connection.ID)]:
		status = StatusUnreachable
	}
	unsupported := 0
	for _, view := range connection.Views {
		if viewUnsupported(view) {
			unsupported++
		}
	}
	return Summary{
		ID:                   connection.ID,
		Name:                 connection.Name,
		ServerURL:            connection.ServerURL,
		JellyfinUserName:     connection.JellyfinUserName,
		Status:               status,
		UnsupportedViewCount: unsupported,
		CreatedAt:            connection.CreatedAt,
		LastVerifiedAt:       connection.LastVerifiedAt,
	}
}

// ListSummaries returns the account's connections in creation order.
func (s *Store) ListSummaries(account string) []Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	connections := s.data.Accounts[account]
	result := make([]Summary, 0, len(connections))
	for _, connection := range connections {
		result = append(result, s.summaryLocked(account, connection))
	}
	return result
}

// ListConnections returns copies of the account's connections in creation
// order. Callers inside the package use it for catalogue requests; API layers
// must only expose summaries.
func (s *Store) ListConnections(account string) []Connection {
	s.mu.Lock()
	defer s.mu.Unlock()
	connections := s.data.Accounts[account]
	result := make([]Connection, 0, len(connections))
	for _, connection := range connections {
		result = append(result, cloneConnection(connection))
	}
	return result
}

// Get returns a copy of one stored connection.
func (s *Store) Get(account, id string) (Connection, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, connection := range s.data.Accounts[account] {
		if connection.ID == id {
			return cloneConnection(connection), true
		}
	}
	return Connection{}, false
}

// DeviceIDFor finds the device id of an existing sign-in for this server and
// Jellyfin user so a password re-auth sends the same DeviceId header again.
func (s *Store) DeviceIDFor(account, normalizedServerURL, username string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, connection := range s.data.Accounts[account] {
		if connection.ServerURL == normalizedServerURL && strings.EqualFold(strings.TrimSpace(connection.JellyfinUserName), strings.TrimSpace(username)) {
			return connection.DeviceID
		}
	}
	return ""
}

// Upsert stores a successful sign-in. Updating an existing connection id keeps
// its creation time, name and device id so bookmarks and Jellyfin sessions stay
// stable; the caller supplies a candidate built from the latest auth result.
func (s *Store) Upsert(account string, candidate Connection, now time.Time) (Summary, error) {
	account = strings.TrimSpace(account)
	if account == "" || candidate.ID == "" || candidate.ServerURL == "" || candidate.JellyfinUserID == "" || candidate.DeviceID == "" || candidate.AccessToken == "" {
		return Summary{}, ErrInvalidURL
	}
	candidateHasViews := candidate.Views != nil
	candidateViewsAt := candidate.ViewsUpdatedAt
	candidate = cloneConnection(candidate)
	if candidate.Views == nil {
		candidate.Views = []View{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := append([]Connection(nil), previous...)
	found := -1
	for index, connection := range connections {
		if connection.ID == candidate.ID {
			found = index
			break
		}
	}
	if found >= 0 {
		existing := connections[found]
		merged := candidate
		merged.ID = existing.ID
		if !existing.CreatedAt.IsZero() {
			merged.CreatedAt = existing.CreatedAt
		}
		if existing.Name != "" {
			merged.Name = existing.Name
		}
		if existing.DeviceID != "" {
			merged.DeviceID = existing.DeviceID
		}
		if strings.TrimSpace(merged.JellyfinUserName) == "" && existing.JellyfinUserName != "" {
			merged.JellyfinUserName = existing.JellyfinUserName
		}
		// A sign-in that did not fetch views (or a fresh fetch without a
		// timestamp) must not wipe the cached library list: stale views are
		// better than an empty rail, and the next refresh replaces them.
		if !candidateHasViews || (len(candidate.Views) == 0 && candidateViewsAt.IsZero()) {
			merged.Views = existing.Views
			merged.ViewsUpdatedAt = existing.ViewsUpdatedAt
			merged.FavoriteMovies = existing.FavoriteMovies
			merged.FavoriteShows = existing.FavoriteShows
		} else if candidateViewsAt.IsZero() {
			merged.ViewsUpdatedAt = existing.ViewsUpdatedAt
			merged.FavoriteMovies = existing.FavoriteMovies
			merged.FavoriteShows = existing.FavoriteShows
		}
		merged.NeedsReauth = false
		if merged.LastVerifiedAt.IsZero() {
			merged.LastVerifiedAt = now.UTC()
		}
		connections[found] = merged
	} else {
		if len(connections) >= MaximumConnectionsPerAccount {
			return Summary{}, ErrLimit
		}
		if candidate.CreatedAt.IsZero() {
			candidate.CreatedAt = now.UTC()
		}
		if candidate.LastVerifiedAt.IsZero() {
			candidate.LastVerifiedAt = now.UTC()
		}
		connections = append(connections, candidate)
		found = len(connections) - 1
	}
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		if len(previous) == 0 {
			delete(s.data.Accounts, account)
		} else {
			s.data.Accounts[account] = previous
		}
		return Summary{}, err
	}
	delete(s.unreachable, unreachableKey(account, candidate.ID))
	return s.summaryLocked(account, connections[found]), nil
}

// Rename changes the display name only.
func (s *Store) Rename(account, id, name string) (Summary, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maximumNameRunes {
		return Summary{}, ErrInvalidName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := append([]Connection(nil), previous...)
	found := false
	for index := range connections {
		if connections[index].ID == id {
			connections[index].Name = name
			found = true
			break
		}
	}
	if !found {
		return Summary{}, ErrNotFound
	}
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return Summary{}, err
	}
	for _, connection := range connections {
		if connection.ID == id {
			return s.summaryLocked(account, connection), nil
		}
	}
	return Summary{}, ErrNotFound
}

// SetNeedsReauth persists the sign-in-expired flag for one connection.
func (s *Store) SetNeedsReauth(account, id string, value bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := append([]Connection(nil), previous...)
	found := false
	for index := range connections {
		if connections[index].ID == id {
			connections[index].NeedsReauth = value
			found = true
			break
		}
	}
	if !found {
		return ErrNotFound
	}
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return err
	}
	if value {
		delete(s.unreachable, unreachableKey(account, id))
	}
	return nil
}

// MarkVerified clears needs_reauth after a successful token check and records
// the new verification time and Jellyfin display name.
func (s *Store) MarkVerified(account, id string, at time.Time, jellyfinUserName string) (Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := append([]Connection(nil), previous...)
	found := -1
	for index := range connections {
		if connections[index].ID == id {
			found = index
			break
		}
	}
	if found < 0 {
		return Summary{}, ErrNotFound
	}
	connections[found].NeedsReauth = false
	connections[found].LastVerifiedAt = at.UTC()
	if trimmed := strings.TrimSpace(jellyfinUserName); trimmed != "" {
		connections[found].JellyfinUserName = trimmed
	}
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return Summary{}, err
	}
	delete(s.unreachable, unreachableKey(account, id))
	return s.summaryLocked(account, connections[found]), nil
}

// SetViews replaces the cached view list and its refresh timestamp after a
// successful GET /Users/{uid}/Views. It clears the process-local unreachable
// mark because a completed refresh proves the server is reachable again.
func (s *Store) SetViews(account, id string, views []View, favoriteMovies, favoriteShows int, at time.Time) (Summary, error) {
	account = strings.TrimSpace(account)
	viewsCopy := append([]View{}, views...)
	if favoriteMovies < 0 {
		favoriteMovies = 0
	}
	if favoriteShows < 0 {
		favoriteShows = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := append([]Connection(nil), previous...)
	found := -1
	for index, connection := range connections {
		if connection.ID == id {
			found = index
			break
		}
	}
	if found < 0 {
		return Summary{}, ErrNotFound
	}
	connections[found].Views = viewsCopy
	connections[found].ViewsUpdatedAt = at.UTC()
	connections[found].FavoriteMovies = favoriteMovies
	connections[found].FavoriteShows = favoriteShows
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return Summary{}, err
	}
	delete(s.unreachable, unreachableKey(account, id))
	return s.summaryLocked(account, connections[found]), nil
}

// MarkViewsStale clears the cached views timestamp while keeping the current
// views and favorite counts as a fallback, so the next library list schedules
// a fresh read. A favorite change uses it when the refresh cannot complete.
func (s *Store) MarkViewsStale(account, id string) error {
	account = strings.TrimSpace(account)
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := append([]Connection(nil), previous...)
	found := -1
	for index, connection := range connections {
		if connection.ID == id {
			found = index
			break
		}
	}
	if found < 0 {
		return ErrNotFound
	}
	connections[found].ViewsUpdatedAt = time.Time{}
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return err
	}
	return nil
}

// SetUnreachable records process-local reachability from a failed refresh.
func (s *Store) SetUnreachable(account, id string, value bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := unreachableKey(account, id)
	if value {
		s.unreachable[key] = true
		return
	}
	delete(s.unreachable, key)
}

// Remove deletes one connection and returns the record so the caller can send
// a best-effort upstream logout with its token.
func (s *Store) Remove(account, id string) (Connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]Connection(nil), s.data.Accounts[account]...)
	connections := make([]Connection, 0, len(previous))
	var removed Connection
	found := false
	for _, connection := range previous {
		if connection.ID == id {
			removed = cloneConnection(connection)
			found = true
			continue
		}
		connections = append(connections, connection)
	}
	if !found {
		return Connection{}, ErrNotFound
	}
	s.data.Accounts[account] = connections
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return Connection{}, err
	}
	delete(s.unreachable, unreachableKey(account, id))
	return removed, nil
}

// DeleteAccount removes every connection for one Mochil account and returns the
// removed records for best-effort upstream logout.
func (s *Store) DeleteAccount(account string) ([]Connection, error) {
	account = strings.TrimSpace(account)
	if account == "" {
		return nil, ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, exists := s.data.Accounts[account]
	if !exists {
		return nil, nil
	}
	removed := make([]Connection, len(previous))
	for index, connection := range previous {
		removed[index] = cloneConnection(connection)
	}
	delete(s.data.Accounts, account)
	if err := s.saveLocked(); err != nil {
		s.data.Accounts[account] = previous
		return nil, err
	}
	prefix := account + "\x00"
	for key := range s.unreachable {
		if strings.HasPrefix(key, prefix) {
			delete(s.unreachable, key)
		}
	}
	return removed, nil
}
