package jellyfinsource

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"mochil/internal/video"
)

// StartPlaylist runs Jellyfin's PlaybackInfo for one item/audio/quality/source,
// records the transcode session and returns the rewritten master playlist. An
// empty sourceID keeps the default source choice; a non-empty one pins playback
// to that exact MediaSource and rejects an unknown id as ErrNotFound.
func (s *Service) StartPlaylist(ctx context.Context, account, libraryID, itemID string, audioIndex int, quality, sourceID string, android bool) (HLSPlaylist, error) {
	quality, valid := canonicalQuality(quality)
	if !valid {
		return HLSPlaylist{}, ErrNotFound
	}
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return HLSPlaylist{}, ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || audioIndex < 0 || len(sourceID) > 512 {
		return HLSPlaylist{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return HLSPlaylist{}, err
	}
	playbackID, err := s.reservePlayback(account, connection, library, itemID, audioIndex, quality, sourceID)
	if err != nil {
		return HLSPlaylist{}, err
	}
	info, err := s.fetchPlaybackInfo(ctx, connection, itemID, audioIndex, quality, sourceID)
	if err != nil {
		s.dropPlayback(playbackID, false)
		if errors.Is(err, ErrNotFound) {
			return HLSPlaylist{}, ErrNotFound
		}
		return HLSPlaylist{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	if info.TranscodingURL == "" {
		playlist, fallbackErr := s.startRemotePlayback(ctx, account, connection, library, playbackID, itemID, audioIndex, quality, info, android)
		if fallbackErr != nil {
			s.dropPlayback(playbackID, false)
			if errors.Is(fallbackErr, ErrNotFound) || errors.Is(fallbackErr, ErrTranscodeUnavailable) ||
				errors.Is(fallbackErr, ErrNotReady) || errors.Is(fallbackErr, ErrTooManyStreams) {
				return HLSPlaylist{}, fallbackErr
			}
			return HLSPlaylist{}, s.recordCatalogueFailure(account, connection.ID, fallbackErr)
		}
		return playlist, nil
	}
	playSessionID, mediaSourceID, upstreamText := info.PlaySessionID, info.MediaSourceID, info.TranscodingURL
	var staleCleanup *activeEncodingCleanup
	s.playbackMu.Lock()
	if playback := s.playbacks[playbackID]; playback != nil {
		playback.playSessionID = playSessionID
		playback.encodingSessionID = playSessionID
		playback.mediaSourceID = mediaSourceID
	} else {
		snapshot := activeEncodingCleanup{
			baseURL:       connection.ServerURL,
			deviceID:      connection.DeviceID,
			accessToken:   connection.AccessToken,
			playSessionID: playSessionID,
		}
		staleCleanup = &snapshot
	}
	s.playbackMu.Unlock()
	if staleCleanup != nil {
		s.deleteActiveEncodings([]activeEncodingCleanup{*staleCleanup})
		return HLSPlaylist{}, ErrNotFound
	}
	upstream, err := url.Parse(upstreamText)
	if err != nil {
		s.dropPlayback(playbackID, true)
		return HLSPlaylist{}, ErrBadResponse
	}
	playlistData, err := s.fetchPlaylist(ctx, connection, upstream)
	if err != nil {
		if errors.Is(err, ErrUpstreamAuth) {
			// The token was rejected: drop the playback without sending
			// another upstream request carrying that token.
			s.dropPlayback(playbackID, false)
		} else {
			s.dropPlayback(playbackID, true)
		}
		return HLSPlaylist{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	rewritten, err := s.rewritePlaylist(playbackID, upstream, playlistData, android)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			s.dropPlayback(playbackID, true)
			return HLSPlaylist{}, ErrBadResponse
		}
		s.dropPlayback(playbackID, false)
		return HLSPlaylist{}, ErrNotFound
	}
	return HLSPlaylist{PlaybackID: playbackID, Data: rewritten}, nil
}

// HLSPlaylist fetches and rewrites a variant/media playlist resource.
func (s *Service) HLSPlaylist(ctx context.Context, account, libraryID, itemID, sourceID string, audioIndex int, quality, playbackID, resourceID string, android bool) ([]byte, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return nil, ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || len(sourceID) > 512 {
		return nil, ErrNotFound
	}
	quality, valid := canonicalQuality(quality)
	if !valid {
		return nil, ErrNotFound
	}
	var upstreamText string
	var expiredCleanup activeEncodingCleanup
	expired := false
	s.playbackMu.Lock()
	playback := s.playbacks[playbackID]
	if playback == nil || playback.account != account || playback.connectionID != connection.ID ||
		playback.libraryID != library.ID || playback.itemID != itemID || playback.sourceID != sourceID ||
		playback.audioIndex != audioIndex || playback.quality != quality {
		s.playbackMu.Unlock()
		return nil, ErrNotFound
	}
	if s.now().Sub(playback.lastAccess) > s.playbackIdleDuration() {
		expiredCleanup = cleanupSnapshot(playback)
		delete(s.playbacks, playbackID)
		activeProcessPlaybacks.Add(-1)
		expired = true
	} else {
		resource, exists := playback.resources[resourceID]
		if !exists || resource.Ext != "m3u8" {
			s.playbackMu.Unlock()
			return nil, ErrNotFound
		}
		upstreamText = resource.URL
		playback.lastAccess = s.now()
	}
	s.playbackMu.Unlock()
	if expired {
		s.deleteActiveEncodings([]activeEncodingCleanup{expiredCleanup})
		return nil, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		s.discardConnectionPlaybacks(account, connection.ID)
		return nil, err
	}
	upstream, err := url.Parse(upstreamText)
	if err != nil {
		return nil, ErrNotFound
	}
	baseURL, _ := url.Parse(connection.ServerURL)
	if baseURL == nil || !sameOrigin(upstream, baseURL) {
		s.dropPlayback(playbackID, false)
		return nil, ErrNotFound
	}
	playlistData, err := s.fetchPlaylist(ctx, connection, upstream)
	if err != nil {
		if errors.Is(err, ErrUpstreamAuth) {
			_ = s.store.SetNeedsReauth(account, connection.ID, true)
			s.dropPlayback(playbackID, false)
			s.discardConnectionPlaybacks(account, connection.ID)
			return nil, ErrReauth
		}
		return nil, s.recordCatalogueFailure(account, connection.ID, err)
	}
	rewritten, err := s.rewritePlaylist(playbackID, upstream, playlistData, android)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, ErrBadResponse
	}
	return rewritten, nil
}

// OpenHLSMedia opens one media segment from an active playback, forwarding
// Range requests. The caller relays and closes the returned response.
func (s *Service) OpenHLSMedia(ctx context.Context, account, libraryID, itemID, sourceID string, audioIndex int, quality, playbackID, resourceID, ext, rangeHeader, ifRange string) (*ProxiedResponse, error) {
	if ext != "ts" && ext != "m4s" {
		return nil, ErrNotFound
	}
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return nil, ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || len(sourceID) > 512 {
		return nil, ErrNotFound
	}
	quality, valid := canonicalQuality(quality)
	if !valid {
		return nil, ErrNotFound
	}
	var upstreamText string
	var localName string
	var remote *video.RemoteHLS
	var proxy *streamProxy
	var expiredCleanup activeEncodingCleanup
	expired := false
	badOrigin := false
	s.playbackMu.Lock()
	playback := s.playbacks[playbackID]
	if playback == nil || playback.account != account || playback.connectionID != connection.ID ||
		playback.libraryID != library.ID || playback.itemID != itemID || playback.sourceID != sourceID ||
		playback.audioIndex != audioIndex || playback.quality != quality {
		s.playbackMu.Unlock()
		return nil, ErrNotFound
	}
	if s.now().Sub(playback.lastAccess) > s.playbackIdleDuration() {
		expiredCleanup = cleanupSnapshot(playback)
		delete(s.playbacks, playbackID)
		activeProcessPlaybacks.Add(-1)
		expired = true
	} else {
		resource, exists := playback.resources[resourceID]
		if !exists || resource.Ext != ext {
			s.playbackMu.Unlock()
			return nil, ErrNotFound
		}
		if playback.remote != nil {
			remote, proxy, localName = playback.remote, playback.proxy, resource.URL
			playback.lastAccess = s.now()
		} else {
			upstreamText = resource.URL
			baseURL, baseErr := url.Parse(playback.baseURL)
			upstreamParsed, upstreamErr := url.Parse(upstreamText)
			if baseErr != nil || upstreamErr != nil || !sameOrigin(upstreamParsed, baseURL) {
				badOrigin = true
				delete(s.playbacks, playbackID)
				activeProcessPlaybacks.Add(-1)
				expiredCleanup = cleanupSnapshot(playback)
			} else {
				playback.lastAccess = s.now()
			}
		}
	}
	s.playbackMu.Unlock()
	if expired || badOrigin {
		s.deleteActiveEncodings([]activeEncodingCleanup{expiredCleanup})
		return nil, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		s.discardConnectionPlaybacks(account, connection.ID)
		return nil, err
	}
	if remote != nil {
		if proxy != nil && proxy.AuthFailed() {
			return nil, s.dropRemoteReauth(playbackID, account, connection.ID)
		}
		segment, ok := remoteSegmentNumber(localName)
		if !ok {
			return nil, ErrNotFound
		}
		if err := remote.EnsureSegment(segment); err != nil {
			if proxy != nil && proxy.AuthFailed() {
				return nil, s.dropRemoteReauth(playbackID, account, connection.ID)
			}
			return nil, ErrNotReady
		}
		return s.openRemoteMedia(playbackID, account, connection.ID, remote, proxy, localName)
	}
	upstream, err := url.Parse(upstreamText)
	if err != nil {
		return nil, ErrNotFound
	}
	sanitized, err := sanitizeJellyfinURL(upstream)
	if err != nil {
		return nil, ErrNotFound
	}
	requestCtx, cancel := context.WithCancel(ctx)
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, sanitized.String(), nil)
	if err != nil {
		cancel()
		return nil, ErrUpstreamUnreachable
	}
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	if rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}
	if ifRange != "" {
		request.Header.Set("If-Range", ifRange)
	}
	response, err := s.client.httpClient.Do(request)
	if err != nil {
		cancel()
		if errors.Is(err, ErrAddressBlocked) {
			return nil, ErrAddressNotAllowed
		}
		return nil, ErrUnreachable
	}
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		_ = response.Body.Close()
		cancel()
		_ = s.store.SetNeedsReauth(account, connection.ID, true)
		s.dropPlayback(playbackID, false)
		s.discardConnectionPlaybacks(account, connection.ID)
		return nil, ErrReauth
	case response.StatusCode >= 300 && response.StatusCode < 400:
		_ = response.Body.Close()
		cancel()
		return nil, ErrRedirect
	case response.StatusCode == http.StatusOK || response.StatusCode == http.StatusPartialContent || response.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		return &ProxiedResponse{
			StatusCode: response.StatusCode,
			Header:     selectedStreamHeaders(response.Header, false),
			Body:       response.Body,
			cancel:     cancel,
		}, nil
	case response.StatusCode >= 500:
		_ = response.Body.Close()
		cancel()
		return nil, ErrUnreachable
	default:
		_ = response.Body.Close()
		cancel()
		return nil, ErrBadResponse
	}
}
