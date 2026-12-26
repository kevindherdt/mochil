package jellyfinsource

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"mochil/internal/video"
)

var (
	ErrRejected          = errors.New("Jellyfin rejected that username or password.")
	ErrReauth            = errors.New("Jellyfin sign-in expired — sign in again in Settings")
	ErrRedirect          = errors.New("Jellyfin returned a redirect; enter its final URL.")
	ErrUnreachable       = errors.New("Could not reach that Jellyfin server.")
	ErrBadResponse       = errors.New("Jellyfin returned an unexpected response.")
	ErrAddressNotAllowed = errors.New("That Jellyfin address is not allowed.")
)

// Service coordinates the connection store and the upstream Jellyfin client.
// All web routes and account lifecycle hooks call this type.
type Service struct {
	store  *Store
	client *Client
	now    func() time.Time

	// Quick Connect pending sessions live only in memory. Values come from
	// Options so tests can shorten intervals instead of waiting on real timers.
	// pendingClosed stops new pollers once Close begins, and pollerWG lets Close
	// wait for every poller goroutine it cancelled.
	pollInterval        time.Duration
	pendingTTL          time.Duration
	maxUnreachablePolls int
	pendingMu           sync.Mutex
	pending             map[string]*pendingQuickConnect
	pendingClosed       bool
	pollerWG            sync.WaitGroup
	quickConnectHooks   *quickConnectTestHooks

	// Catalogue caches live only in memory. views refresh is single-flight per
	// connection and season numbers are cached for 60 s per connection+view.
	catalogueMu       sync.Mutex
	refreshingViews   map[string]bool
	lastViewsAttempt  map[string]time.Time
	viewsRefreshLocks keyedLimiter
	catalogueLimiter  keyedLimiter
	artworkLimiter    keyedLimiter
	seasonMu          sync.Mutex
	seasonCache       map[string]seasonCacheEntry
	seasonInflight    map[string]*seasonFlight

	// Direct stream reservations are per connection and released when the
	// proxied response body closes.
	directMu      sync.Mutex
	directStreams map[string]int

	// Playback sessions and subtitle source lookups live only in memory and
	// never touch disk. playbackMu guards playbacks and every mutable field of
	// its entries (last access, resource maps, PlaySessionId).
	playbackMu            sync.Mutex
	playbacks             map[string]*jellyfinPlayback
	playbackClosed        bool
	playbackStop          chan struct{}
	playbackDone          chan struct{}
	playbackIdleTTL       time.Duration
	playbackSweepInterval time.Duration
	playlistTimeout       time.Duration
	subtitleMu            sync.Mutex
	subtitleItems         map[string]subtitleItemEntry
	subtitleTimeout       time.Duration
	// videoMu guards the optional video transcode runtime; it may be attached
	// after the service exists when video becomes needed at runtime.
	videoMu sync.RWMutex
	hls     *video.HLSStore

	// Extracted embedded subtitles are cached in memory and on disk (bounded),
	// coalesced per track and rate-limited so a burst cannot spawn many ffmpeg
	// runs.
	subtitleExtractor      video.RemoteSubtitleExtractor
	subtitleExtractTimeout time.Duration
	subtitleCacheDirectory string
	subtitleExtractMu      sync.Mutex
	subtitleExtractCache   map[string]subtitleCacheEntry
	subtitleExtractOrder   []string
	subtitleExtractBytes   int
	subtitleInflight       map[string]*subtitleExtractionCall
	subtitleWindowInflight map[string]*subtitleWindowCall
	subtitleSlots          chan struct{}

	// Progress playback sessions live only in memory. progressMu guards the
	// map; each session's mutex serializes its own Jellyfin reports.
	// progressItemLocks serializes each account+connection+item checkpoint
	// from the UserData read through the guard and write; entries are removed
	// when idle and other items never share a lock.
	progressMu            sync.Mutex
	progressItemLocks     keyedLimiter
	progressSessions      map[string]*progressSession
	progressClosed        bool
	progressStop          chan struct{}
	progressDone          chan struct{}
	progressIdleTTL       time.Duration
	progressSweepInterval time.Duration
}

// NewService wires a store to a fresh SSRF-safe client with production timings.
func NewService(store *Store) *Service {
	return NewServiceWithOptions(store, Options{})
}

// NewServiceWithOptions is NewService with optional Quick Connect timings.
// Zero values keep the documented production defaults.
func NewServiceWithOptions(store *Store, options Options) *Service {
	service := &Service{
		store:                  store,
		client:                 NewClient(),
		now:                    time.Now,
		pollInterval:           options.PollInterval,
		pendingTTL:             options.PendingTTL,
		maxUnreachablePolls:    options.MaxUnreachablePolls,
		pending:                map[string]*pendingQuickConnect{},
		refreshingViews:        map[string]bool{},
		lastViewsAttempt:       map[string]time.Time{},
		seasonCache:            map[string]seasonCacheEntry{},
		seasonInflight:         map[string]*seasonFlight{},
		directStreams:          map[string]int{},
		playbacks:              map[string]*jellyfinPlayback{},
		playbackIdleTTL:        options.PlaybackIdleTTL,
		playbackSweepInterval:  options.PlaybackSweepInterval,
		playlistTimeout:        options.PlaylistTimeout,
		subtitleItems:          map[string]subtitleItemEntry{},
		subtitleTimeout:        options.SubtitleTimeout,
		hls:                    options.HLS,
		subtitleExtractor:      options.SubtitleExtractor,
		subtitleExtractTimeout: options.SubtitleExtractTimeout,
		subtitleCacheDirectory: strings.TrimSpace(options.SubtitleCacheDirectory),
		subtitleExtractCache:   map[string]subtitleCacheEntry{},
		subtitleInflight:       map[string]*subtitleExtractionCall{},
		subtitleWindowInflight: map[string]*subtitleWindowCall{},
		subtitleSlots:          make(chan struct{}, maximumConcurrentSubtitleExtractions),
		progressSessions:       map[string]*progressSession{},
		progressIdleTTL:        options.ProgressIdleTTL,
		progressSweepInterval:  options.ProgressSweepInterval,
	}
	if service.subtitleExtractor == nil && service.hls != nil {
		if extractor, err := service.hls.NewRemoteSubtitleExtractor(options.SubtitleExtractTimeout); err == nil {
			service.subtitleExtractor = extractor
		}
	}
	if service.pollInterval <= 0 {
		service.pollInterval = defaultQuickConnectPollInterval
	}
	if service.pendingTTL <= 0 {
		service.pendingTTL = defaultQuickConnectTTL
	}
	if service.maxUnreachablePolls <= 0 {
		service.maxUnreachablePolls = defaultMaxUnreachablePolls
	}
	return service
}

// SetVideoResources attaches the video module's HLS store when it becomes
// available after this service was constructed (for example when the first
// Jellyfin connection is added at runtime). It also builds the remote subtitle
// extractor from that store when none was configured yet.
func (s *Service) SetVideoResources(hls *video.HLSStore) {
	if s == nil || hls == nil {
		return
	}
	s.videoMu.Lock()
	defer s.videoMu.Unlock()
	s.hls = hls
	if s.subtitleExtractor == nil {
		if extractor, err := hls.NewRemoteSubtitleExtractor(s.subtitleExtractTimeout); err == nil {
			s.subtitleExtractor = extractor
		}
	}
}

func (s *Service) videoHLS() *video.HLSStore {
	s.videoMu.RLock()
	defer s.videoMu.RUnlock()
	return s.hls
}

func (s *Service) videoSubtitleExtractor() video.RemoteSubtitleExtractor {
	s.videoMu.RLock()
	defer s.videoMu.RUnlock()
	return s.subtitleExtractor
}

// List returns summaries only, never tokens or device ids.
func (s *Service) List(account string) []Summary {
	return s.store.ListSummaries(account)
}

// HasConnections reports whether any account has a stored Jellyfin connection.
func (s *Service) HasConnections() bool {
	return s != nil && s.store.HasConnections()
}

// AddPassword signs in to a Jellyfin server and stores/updates the connection.
// Re-authenticating the same Jellyfin user on the same server keeps the stable
// connection id and reuses the existing device id.
func (s *Service) AddPassword(ctx context.Context, account, serverURL, username, password string) (Summary, error) {
	account = strings.TrimSpace(account)
	username = strings.TrimSpace(username)
	if account == "" {
		return Summary{}, ErrStore
	}
	normalized, err := NormalizeURL(serverURL)
	if err != nil {
		return Summary{}, err
	}
	if username == "" {
		return Summary{}, ErrMissingCredentials
	}
	deviceID := s.store.DeviceIDFor(account, normalized, username)
	if deviceID == "" {
		deviceID, err = newDeviceID()
		if err != nil {
			return Summary{}, ErrStore
		}
	}
	result, err := s.client.AuthenticateByName(ctx, normalized, username, password, deviceID)
	if err != nil {
		return Summary{}, mapUpstreamError(err)
	}
	if result.AccessToken == "" || result.UserID == "" {
		return Summary{}, ErrBadResponse
	}
	displayName := strings.TrimSpace(result.UserName)
	if displayName == "" {
		displayName = username
	}
	now := s.now().UTC()
	connectionID := ConnectionID(account, normalized, result.UserID)
	// Refresh the library list as part of sign-in. A failure here must not
	// reject a valid sign-in: the connection stays connected with its cached
	// views (if any) and the next library-list refresh retries.
	var cache viewsCache
	var viewsUpdatedAt time.Time
	if fetched, fetchErr := s.fetchViews(ctx, account, connectionID, normalized, deviceID, result.AccessToken, result.UserID); fetchErr == nil {
		cache = fetched
		viewsUpdatedAt = now
	}
	candidate := Connection{
		ID:               connectionID,
		Name:             normalizedHost(normalized),
		ServerURL:        normalized,
		JellyfinUserID:   result.UserID,
		JellyfinUserName: displayName,
		DeviceID:         deviceID,
		AccessToken:      result.AccessToken,
		CreatedAt:        now,
		LastVerifiedAt:   now,
		Views:            cache.Views,
		ViewsUpdatedAt:   viewsUpdatedAt,
		FavoriteMovies:   cache.FavoriteMovies,
		FavoriteShows:    cache.FavoriteShows,
	}
	summary, err := s.store.Upsert(account, candidate, now)
	if err != nil {
		if errors.Is(err, ErrLimit) || errors.Is(err, ErrInvalidURL) {
			return Summary{}, err
		}
		return Summary{}, ErrStore
	}
	return summary, nil
}

// Refresh validates the stored token with Jellyfin. A 401/403 persists
// needs_reauth and returns ErrReauth; other failures mark the connection
// unreachable in memory and return a plain upstream error.
func (s *Service) Refresh(ctx context.Context, account, id string) (Summary, error) {
	record, found := s.store.Get(account, id)
	if !found {
		return Summary{}, ErrNotFound
	}
	if strings.TrimSpace(record.AccessToken) == "" {
		if err := s.store.SetNeedsReauth(account, id, true); err != nil {
			return Summary{}, ErrStore
		}
		return Summary{}, ErrReauth
	}
	user, err := s.client.CurrentUser(ctx, record.ServerURL, record.DeviceID, record.AccessToken)
	if err != nil {
		if errors.Is(err, ErrUpstreamAuth) {
			if markErr := s.store.SetNeedsReauth(account, id, true); markErr != nil {
				return Summary{}, ErrStore
			}
			return Summary{}, ErrReauth
		}
		s.store.SetUnreachable(account, id, true)
		return Summary{}, mapUpstreamError(err)
	}
	if user.UserID != record.JellyfinUserID {
		s.store.SetUnreachable(account, id, true)
		return Summary{}, ErrBadResponse
	}
	if _, err := s.store.MarkVerified(account, id, s.now().UTC(), user.UserName); err != nil {
		if errors.Is(err, ErrNotFound) {
			return Summary{}, ErrNotFound
		}
		return Summary{}, ErrStore
	}
	cache, err := s.fetchViews(ctx, account, record.ID, record.ServerURL, record.DeviceID, record.AccessToken, record.JellyfinUserID)
	if err != nil {
		if errors.Is(err, ErrUpstreamAuth) {
			if markErr := s.store.SetNeedsReauth(account, id, true); markErr != nil {
				return Summary{}, ErrStore
			}
			return Summary{}, ErrReauth
		}
		s.store.SetUnreachable(account, id, true)
		return Summary{}, mapUpstreamError(err)
	}
	summary, err := s.store.SetViews(account, id, cache.Views, cache.FavoriteMovies, cache.FavoriteShows, s.now().UTC())
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Summary{}, ErrNotFound
		}
		return Summary{}, ErrStore
	}
	return summary, nil
}

// Rename changes a connection's display name.
func (s *Service) Rename(account, id, name string) (Summary, error) {
	summary, err := s.store.Rename(account, id, name)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidName), errors.Is(err, ErrNotFound):
			return Summary{}, err
		default:
			return Summary{}, ErrStore
		}
	}
	return summary, nil
}

// Remove deletes a connection locally and sends a best-effort upstream logout.
// Any pending Quick Connect re-auth for this connection is cancelled first, so
// a completion that wins pendingMu still has its row removed and one that
// loses sees the cancellation instead of recreating the row.
func (s *Service) Remove(ctx context.Context, account, id string) error {
	trimmedAccount := strings.TrimSpace(account)
	s.cancelPendingQuickConnect(func(entry *pendingQuickConnect) bool {
		return entry.account == trimmedAccount && entry.connectionID == id
	})
	removed, err := s.store.Remove(account, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return ErrStore
	}
	s.dropConnectionPlaybacks(trimmedAccount, id)
	s.dropConnectionProgressSessions(trimmedAccount, id)
	s.removeSubtitleExtractionConnection(id)
	s.logoutBestEffort([]Connection{removed})
	return nil
}

// DeleteAccount removes every connection for the Mochil account, cancels any
// pending Quick Connect entries for it and sends best-effort upstream logouts.
// Disabling an account does not call this: its rows stay so re-enabling
// restores access with the saved token.
func (s *Service) DeleteAccount(account string) error {
	account = strings.TrimSpace(account)
	s.cancelPendingQuickConnect(func(entry *pendingQuickConnect) bool {
		return entry.account == account
	})
	removed, err := s.store.DeleteAccount(account)
	if err != nil {
		return ErrStore
	}
	s.dropAccountPlaybacks(account)
	s.dropAccountProgressSessions(account)
	for _, connection := range removed {
		s.removeSubtitleExtractionConnection(connection.ID)
	}
	s.logoutBestEffort(removed)
	return nil
}

func (s *Service) logoutBestEffort(records []Connection) {
	if len(records) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
	defer cancel()
	var wait sync.WaitGroup
	for _, record := range records {
		if strings.TrimSpace(record.AccessToken) == "" {
			continue
		}
		wait.Add(1)
		go func(connection Connection) {
			defer wait.Done()
			_ = s.client.Logout(ctx, connection.ServerURL, connection.DeviceID, connection.AccessToken)
		}(record)
	}
	wait.Wait()
}

// ensureUsableConnection returns ErrReauth when the connection's sign-in has
// expired or its token is missing, marking needs_reauth in the latter case.
// Jellyfin 401/403 must stop using the token immediately instead of retrying it
// on every page or artwork card.
func (s *Service) ensureUsableConnection(account string, connection Connection) error {
	if connection.NeedsReauth {
		return ErrReauth
	}
	if strings.TrimSpace(connection.AccessToken) == "" {
		_ = s.store.SetNeedsReauth(account, connection.ID, true)
		return ErrReauth
	}
	return nil
}

func mapUpstreamError(err error) error {
	switch {
	case errors.Is(err, ErrUpstreamAuth):
		return ErrRejected
	case errors.Is(err, ErrUpstreamRedirect):
		return ErrRedirect
	case errors.Is(err, ErrAddressBlocked):
		return ErrAddressNotAllowed
	case errors.Is(err, ErrUpstreamUnreachable):
		return ErrUnreachable
	default:
		return ErrBadResponse
	}
}
