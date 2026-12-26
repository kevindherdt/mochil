package jellyfinsource

import (
	"context"
	"errors"
	"strings"
	"time"

	"mochil/internal/video"
)

const (
	defaultQuickConnectPollInterval = 5 * time.Second
	defaultQuickConnectTTL          = 3 * time.Minute
	defaultMaxUnreachablePolls      = 24

	// MaximumPendingQuickConnectPerAccount bounds one account's unfinished
	// Quick Connect attempts so abandoned pairings cannot pile up in memory.
	MaximumPendingQuickConnectPerAccount = 8
)

var (
	// ErrQuickConnectDisabled means Jellyfin answered 401/403 on initiate or
	// poll: the server has Quick Connect turned off, so password sign-in is the
	// way in.
	ErrQuickConnectDisabled = errors.New("Quick Connect is disabled on this server. Sign in with your Jellyfin username and password instead.")
	// ErrQuickConnectLimit means one account already has 8 unfinished attempts.
	ErrQuickConnectLimit = errors.New("This account already has 8 Quick Connect attempts; wait for one to expire or cancel one.")
	// ErrQuickConnectExpired means the attempt lapsed before initiation finished.
	ErrQuickConnectExpired = errors.New("That Quick Connect code expired. Start Quick Connect again.")
	// ErrQuickConnectRejected means Jellyfin refused the approved secret.
	ErrQuickConnectRejected = errors.New("Jellyfin did not accept that pairing. Start Quick Connect again.")
	// ErrConnectionMismatch means connection_id does not name this server.
	ErrConnectionMismatch = errors.New("That Jellyfin connection does not match that server address.")
)

// Options tunes the server-side Jellyfin timers. Zero fields keep the
// production defaults; tests shorten them instead of sleeping for minutes.
type Options struct {
	PollInterval          time.Duration
	PendingTTL            time.Duration
	MaxUnreachablePolls   int
	PlaybackIdleTTL       time.Duration
	PlaybackSweepInterval time.Duration
	PlaylistTimeout       time.Duration
	SubtitleTimeout       time.Duration
	// SubtitleExtractTimeout bounds one ffmpeg pass that extracts an embedded
	// text subtitle from the direct stream. Zero keeps the 120 s default.
	SubtitleExtractTimeout time.Duration
	// SubtitleExtractor overrides the ffmpeg remote subtitle extractor; tests
	// inject a fake here. When nil and HLS is set, one is built from the HLS
	// store's ffmpeg binary.
	SubtitleExtractor video.RemoteSubtitleExtractor
	// SubtitleCacheDirectory stores extracted embedded subtitles on disk so a
	// restart keeps them. Empty keeps the in-memory cache only.
	SubtitleCacheDirectory string
	ProgressIdleTTL        time.Duration
	ProgressSweepInterval  time.Duration
	// HLS is the shared Mochil video HLS store used only as a fallback when a
	// Jellyfin server offers direct play but no transcode URL.
	HLS *video.HLSStore
}

// QuickConnectState is what a browser polling a pending id sees.
type QuickConnectState string

const (
	QuickConnectStatePending    QuickConnectState = "pending"
	QuickConnectStateAuthorized QuickConnectState = "authorized"
	QuickConnectStateExpired    QuickConnectState = "expired"
	QuickConnectStateFailed     QuickConnectState = "failed"
)

// QuickConnect is the only shape returned to a browser for a pairing attempt.
// Code is the human display code (grouped in threes); Secret, the access token
// and the device id never appear here.
type QuickConnect struct {
	PendingID    string            `json:"pending_id"`
	Code         string            `json:"code"`
	Status       QuickConnectState `json:"status"`
	ConnectionID string            `json:"connection_id,omitempty"`
	ExpiresAt    time.Time         `json:"expires_at"`
	Error        string            `json:"error,omitempty"`
}

type pendingQuickConnect struct {
	id           string
	account      string
	serverURL    string
	connectionID string
	deviceID     string
	code         string
	secret       string
	expiresAt    time.Time
	ctx          context.Context
	cancel       context.CancelFunc

	// status, connectionID (once finished) and error are read by status calls
	// and written by the poller under Service.pendingMu.
	status QuickConnectState
	error  string
}

func (s *Service) quickConnectPollInterval() time.Duration {
	if s.pollInterval > 0 {
		return s.pollInterval
	}
	return defaultQuickConnectPollInterval
}

func (s *Service) quickConnectPendingTTL() time.Duration {
	if s.pendingTTL > 0 {
		return s.pendingTTL
	}
	return defaultQuickConnectTTL
}

func (s *Service) quickConnectMaxUnreachablePolls() int {
	if s.maxUnreachablePolls > 0 {
		return s.maxUnreachablePolls
	}
	return defaultMaxUnreachablePolls
}

func (s *Service) serviceNow() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) ensurePendingMapLocked() map[string]*pendingQuickConnect {
	if s.pending == nil {
		s.pending = map[string]*pendingQuickConnect{}
	}
	return s.pending
}

func (s *Service) pruneInactivePendingLocked(now time.Time) {
	pending := s.ensurePendingMapLocked()
	for id, entry := range pending {
		if entry.status != QuickConnectStatePending || !now.Before(entry.expiresAt) {
			delete(pending, id)
			if entry.cancel != nil {
				entry.cancel()
			}
		}
	}
}

// reserveQuickConnect reserves one of the account's 8 pending slots before the
// upstream initiate call, so concurrent starts cannot exceed the bound.
func (s *Service) reserveQuickConnect(account, serverURL, connectionID, deviceID string, now time.Time) (*pendingQuickConnect, error) {
	pendingID, err := newPendingID()
	if err != nil {
		return nil, ErrStore
	}
	expiresAt := now.Add(s.quickConnectPendingTTL())
	ctx, cancel := context.WithDeadline(context.Background(), expiresAt)
	entry := &pendingQuickConnect{
		id:           pendingID,
		account:      account,
		serverURL:    serverURL,
		connectionID: connectionID,
		deviceID:     deviceID,
		expiresAt:    expiresAt.UTC(),
		ctx:          ctx,
		cancel:       cancel,
		status:       QuickConnectStatePending,
	}
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	if s.pendingClosed {
		cancel()
		return nil, ErrQuickConnectExpired
	}
	pending := s.ensurePendingMapLocked()
	// Finished attempts (authorized/failed) and expired ones must not consume
	// pending slots for the rest of the TTL: the cap bounds only attempts that
	// are still running and that a user could cancel.
	s.pruneInactivePendingLocked(now)
	count := 0
	for _, existing := range pending {
		if existing.account == account && existing.status == QuickConnectStatePending {
			count++
		}
	}
	if count >= MaximumPendingQuickConnectPerAccount {
		cancel()
		return nil, ErrQuickConnectLimit
	}
	pending[pendingID] = entry
	return entry, nil
}

func (s *Service) dropPending(entry *pendingQuickConnect) {
	s.pendingMu.Lock()
	pending := s.ensurePendingMapLocked()
	if current, ok := pending[entry.id]; ok && current == entry {
		delete(pending, entry.id)
	}
	s.pendingMu.Unlock()
	entry.cancel()
}

// InitiateQuickConnect starts a pairing attempt. The Jellyfin secret stays on
// the server; the browser receives the pending id, grouped display code and
// expiry. connectionID is optional and marks a re-auth of an existing
// connection so its device id is reused and the same connection id is updated
// in place once the code is approved.
func (s *Service) InitiateQuickConnect(ctx context.Context, account, serverURL, connectionID string) (QuickConnect, error) {
	account = strings.TrimSpace(account)
	connectionID = strings.TrimSpace(connectionID)
	if account == "" {
		return QuickConnect{}, ErrStore
	}
	normalized, err := NormalizeURL(serverURL)
	if err != nil {
		return QuickConnect{}, err
	}
	deviceID := ""
	if connectionID != "" {
		record, found := s.store.Get(account, connectionID)
		if !found {
			return QuickConnect{}, ErrNotFound
		}
		if record.ServerURL != normalized {
			return QuickConnect{}, ErrConnectionMismatch
		}
		deviceID = record.DeviceID
	}
	if deviceID == "" {
		deviceID, err = newDeviceID()
		if err != nil {
			return QuickConnect{}, ErrStore
		}
	}
	entry, err := s.reserveQuickConnect(account, normalized, connectionID, deviceID, s.serviceNow())
	if err != nil {
		return QuickConnect{}, err
	}
	rawCode, secret, err := s.client.InitiateQuickConnect(ctx, normalized, deviceID)
	if err != nil {
		s.dropPending(entry)
		if errors.Is(err, ErrUpstreamAuth) {
			return QuickConnect{}, ErrQuickConnectDisabled
		}
		return QuickConnect{}, mapUpstreamError(err)
	}
	displayCode := formatQuickConnectCode(rawCode)
	if displayCode == "" {
		s.dropPending(entry)
		return QuickConnect{}, ErrBadResponse
	}

	s.pendingMu.Lock()
	pending := s.ensurePendingMapLocked()
	current, stillPending := pending[entry.id]
	if !stillPending || current != entry {
		s.pendingMu.Unlock()
		entry.cancel()
		return QuickConnect{}, ErrQuickConnectExpired
	}
	entry.code = displayCode
	entry.secret = secret
	s.pollerWG.Add(1)
	snapshot := s.quickConnectSnapshotLocked(entry)
	s.pendingMu.Unlock()

	go s.runQuickConnectPoller(entry)
	return snapshot, nil
}

func (s *Service) quickConnectSnapshotLocked(entry *pendingQuickConnect) QuickConnect {
	return QuickConnect{
		PendingID:    entry.id,
		Code:         entry.code,
		Status:       entry.status,
		ConnectionID: entry.connectionID,
		ExpiresAt:    entry.expiresAt,
		Error:        entry.error,
	}
}

// quickConnectTestHooks lets tests pause a poller at the boundary where the
// upstream authentication result is already in hand and observe when the
// poller goroutine exits. Production services leave it nil.
type quickConnectTestHooks struct {
	afterAuthenticate func()
	afterPoller       func()
}

func (s *Service) runQuickConnectPoller(entry *pendingQuickConnect) {
	defer s.pollerWG.Done()
	hooks := s.quickConnectHooks
	if hooks != nil && hooks.afterPoller != nil {
		defer hooks.afterPoller()
	}
	ticker := time.NewTicker(s.quickConnectPollInterval())
	defer ticker.Stop()

	unreachable := 0
	for {
		select {
		case <-entry.ctx.Done():
			s.removePendingIfCurrent(entry)
			return
		case <-ticker.C:
		}
		if !s.serviceNow().Before(entry.expiresAt) {
			s.removePendingIfCurrent(entry)
			return
		}

		pollCtx, cancelPoll := context.WithTimeout(entry.ctx, requestTimeout)
		authenticated, err := s.client.QuickConnectPoll(pollCtx, entry.serverURL, entry.secret, entry.deviceID)
		cancelPoll()
		if err != nil {
			if entry.ctx.Err() != nil {
				s.removePendingIfCurrent(entry)
				return
			}
			switch {
			case errors.Is(err, ErrUpstreamAuth):
				s.finishPending(entry, QuickConnectStateFailed, "", ErrQuickConnectDisabled.Error())
				return
			case errors.Is(err, ErrUpstreamUnreachable):
				unreachable++
				if unreachable > s.quickConnectMaxUnreachablePolls() {
					s.finishPending(entry, QuickConnectStateFailed, "", ErrUnreachable.Error())
					return
				}
				continue
			default:
				s.finishPending(entry, QuickConnectStateFailed, "", mapUpstreamError(err).Error())
				return
			}
		}
		unreachable = 0
		if !authenticated {
			continue
		}

		authCtx, cancelAuth := context.WithTimeout(entry.ctx, requestTimeout)
		result, err := s.client.AuthenticateWithQuickConnect(authCtx, entry.serverURL, entry.secret, entry.deviceID)
		cancelAuth()
		if err != nil {
			if entry.ctx.Err() != nil {
				s.removePendingIfCurrent(entry)
				return
			}
			if errors.Is(err, ErrUpstreamAuth) {
				s.finishPending(entry, QuickConnectStateFailed, "", ErrQuickConnectRejected.Error())
				return
			}
			s.finishPending(entry, QuickConnectStateFailed, "", mapUpstreamError(err).Error())
			return
		}
		if hooks != nil && hooks.afterAuthenticate != nil {
			hooks.afterAuthenticate()
		}
		s.completeQuickConnect(entry, result)
		return
	}
}

func (s *Service) completeQuickConnect(entry *pendingQuickConnect, result AuthResult) {
	deviceID := entry.deviceID
	candidateID := ConnectionID(entry.account, entry.serverURL, result.UserID)
	if entry.connectionID != "" && entry.connectionID != candidateID {
		// The approving Jellyfin session belongs to a different Jellyfin user
		// than the connection being re-authenticated. Do not reuse its device
		// id for a new connection.
		if fresh, err := newDeviceID(); err == nil {
			deviceID = fresh
		}
	}
	// Cache the library list as part of sign-in, before taking pendingMu so a
	// slow Jellyfin cannot block cancellation or removal. A failed fetch must
	// not reject a valid authorization: leaving Views nil and ViewsUpdatedAt
	// zero makes Upsert keep any existing cached views, and a new connection
	// is filled by the next stale-while-revalidate refresh.
	var cache viewsCache
	var viewsUpdatedAt time.Time
	viewsCtx, cancelViews := context.WithTimeout(entry.ctx, requestTimeout)
	if fetched, fetchErr := s.fetchViews(viewsCtx, entry.account, candidateID, entry.serverURL, entry.deviceID, result.AccessToken, result.UserID); fetchErr == nil {
		cache = fetched
		viewsUpdatedAt = s.serviceNow().UTC()
	}
	cancelViews()
	now := s.serviceNow().UTC()
	candidate := Connection{
		ID:               candidateID,
		Name:             normalizedHost(entry.serverURL),
		ServerURL:        entry.serverURL,
		JellyfinUserID:   result.UserID,
		JellyfinUserName: strings.TrimSpace(result.UserName),
		DeviceID:         deviceID,
		AccessToken:      result.AccessToken,
		CreatedAt:        now,
		LastVerifiedAt:   now,
		Views:            cache.Views,
		ViewsUpdatedAt:   viewsUpdatedAt,
		FavoriteMovies:   cache.FavoriteMovies,
		FavoriteShows:    cache.FavoriteShows,
	}

	// Hold pendingMu across the liveness check, the Upsert and the status
	// update so cancellation (cancel, expiry, Remove, DeleteAccount) is atomic
	// against completion. Without this, a removal that lands while Jellyfin's
	// authorization response is in flight could be undone by this Upsert,
	// resurrecting a removed connection or leaving an orphan token row for a
	// deleted account. No code path takes the store lock before pendingMu.
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	pending := s.ensurePendingMapLocked()
	if current, ok := pending[entry.id]; !ok || current != entry || entry.status != QuickConnectStatePending || entry.ctx.Err() != nil {
		return
	}
	summary, err := s.store.Upsert(entry.account, candidate, now)
	if err != nil {
		switch {
		case errors.Is(err, ErrLimit), errors.Is(err, ErrInvalidURL):
			s.finishPendingLocked(entry, QuickConnectStateFailed, "", err.Error())
		default:
			s.finishPendingLocked(entry, QuickConnectStateFailed, "", ErrStore.Error())
		}
		return
	}
	s.finishPendingLocked(entry, QuickConnectStateAuthorized, summary.ID, "")
}

func (s *Service) finishPending(entry *pendingQuickConnect, state QuickConnectState, connectionID, message string) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	s.finishPendingLocked(entry, state, connectionID, message)
}

// finishPendingLocked requires pendingMu to be held.
func (s *Service) finishPendingLocked(entry *pendingQuickConnect, state QuickConnectState, connectionID, message string) {
	pending := s.ensurePendingMapLocked()
	current, ok := pending[entry.id]
	if !ok || current != entry || entry.status != QuickConnectStatePending {
		return
	}
	entry.status = state
	entry.connectionID = connectionID
	entry.error = message
	entry.secret = ""
	if state == QuickConnectStateExpired {
		delete(pending, entry.id)
	}
	entry.cancel()
}

func (s *Service) removePendingIfCurrent(entry *pendingQuickConnect) {
	s.pendingMu.Lock()
	pending := s.ensurePendingMapLocked()
	if current, ok := pending[entry.id]; ok && current == entry && entry.status == QuickConnectStatePending {
		delete(pending, entry.id)
	}
	s.pendingMu.Unlock()
}

// QuickConnectStatus returns the current state for a pending id owned by the
// account. Unknown, cancelled or expired ids answer "expired" so a browser
// poll loop always terminates with a real state and never learns whether an id
// exists for another account.
func (s *Service) QuickConnectStatus(account, pendingID string) QuickConnect {
	account = strings.TrimSpace(account)
	now := s.serviceNow()
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	pending := s.ensurePendingMapLocked()
	entry, ok := pending[pendingID]
	if !ok || entry.account != account {
		return QuickConnect{PendingID: pendingID, Status: QuickConnectStateExpired}
	}
	if !now.Before(entry.expiresAt) {
		delete(pending, pendingID)
		if entry.cancel != nil {
			entry.cancel()
		}
		return QuickConnect{PendingID: pendingID, Status: QuickConnectStateExpired}
	}
	return s.quickConnectSnapshotLocked(entry)
}

// CancelQuickConnect drops a pending id owned by the account and stops its
// poller. Cancelling an unknown or already finished id is a no-op.
func (s *Service) CancelQuickConnect(account, pendingID string) {
	account = strings.TrimSpace(account)
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	pending := s.ensurePendingMapLocked()
	entry, ok := pending[pendingID]
	if !ok || entry.account != account {
		return
	}
	delete(pending, pendingID)
	if entry.cancel != nil {
		entry.cancel()
	}
}

func (s *Service) cancelPendingQuickConnect(match func(*pendingQuickConnect) bool) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	pending := s.ensurePendingMapLocked()
	for id, entry := range pending {
		if match(entry) {
			delete(pending, id)
			if entry.cancel != nil {
				entry.cancel()
			}
		}
	}
}

// Close stops every Quick Connect poller still running, waits for those
// goroutines to exit, and drops any active playback sessions. It is called
// when the server handler is shut down so no goroutine outlives its service.
// The connection store is shared with the replacement handler generation and
// is deliberately left open.
func (s *Service) Close() {
	s.pendingMu.Lock()
	s.pendingClosed = true
	pending := s.ensurePendingMapLocked()
	for id, entry := range pending {
		delete(pending, id)
		if entry.cancel != nil {
			entry.cancel()
		}
	}
	s.pendingMu.Unlock()
	s.pollerWG.Wait()
	s.closePlaybacks()
	s.closeProgressSessions()
	s.clearSubtitleExtractions()
}
