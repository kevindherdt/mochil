package jellyfinsource

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mochil/internal/video"
)

const (
	maximumStreamsPerConnection = 4
	maximumStreamsPerProcess    = 16

	defaultPlaybackIdleTTL       = 10 * time.Minute
	defaultPlaybackSweepInterval = time.Minute
	defaultPlaylistTimeout       = 15 * time.Second
	defaultSubtitleTimeout       = 12 * time.Second

	maximumPlaylistBytes        = 512 << 10
	maximumSubtitleBytes        = 2 << 20
	maximumResourcesPerPlayback = 32768
	activeEncodingTimeout       = 2 * time.Second
)

var (
	// ErrTooManyStreams means the per-connection or per-process Jellyfin HLS
	// transcode limit is reached.
	ErrTooManyStreams = errors.New("Too many Jellyfin streams are open")
)

// activeProcessPlaybacks counts every live Jellyfin HLS playback in this
// process, across services, so a settings reload cannot multiply the cap.
var activeProcessPlaybacks atomic.Int64

type jellyfinResource struct {
	URL string
	Ext string
}

type jellyfinPlayback struct {
	id                string
	account           string
	connectionID      string
	libraryID         string
	itemID            string
	sourceID          string
	audioIndex        int
	quality           string
	playSessionID     string
	encodingSessionID string
	mediaSourceID     string
	baseURL           string
	deviceID          string
	accessToken       string
	lastAccess        time.Time
	remote            *video.RemoteHLS
	proxy             *streamProxy
	resources         map[string]jellyfinResource
	byURL             map[string]string
}

type activeEncodingCleanup struct {
	baseURL       string
	deviceID      string
	accessToken   string
	playSessionID string
	remote        *video.RemoteHLS
	proxy         *streamProxy
}

// HLSPlaylist is the rewritten master or media playlist plus the opaque Mochil
// playback id its resource routes point at.
type HLSPlaylist struct {
	PlaybackID string
	Data       []byte
}

// ProxiedResponse is an upstream byte stream that the web layer relays with
// bounded buffering. Close closes the upstream body, cancels the request and
// releases any per-connection stream reservation.
type ProxiedResponse struct {
	StatusCode int
	Header     http.Header
	Body       io.ReadCloser
	cancel     context.CancelFunc
	release    func()
	closeOnce  sync.Once
}

func (p *ProxiedResponse) Close() {
	if p == nil {
		return
	}
	p.closeOnce.Do(func() {
		if p.Body != nil {
			_ = p.Body.Close()
		}
		if p.cancel != nil {
			p.cancel()
		}
		if p.release != nil {
			p.release()
		}
	})
}

func (s *Service) playbackIdleDuration() time.Duration {
	if s.playbackIdleTTL > 0 {
		return s.playbackIdleTTL
	}
	return defaultPlaybackIdleTTL
}

func (s *Service) playbackSweepDuration() time.Duration {
	if s.playbackSweepInterval > 0 {
		return s.playbackSweepInterval
	}
	return defaultPlaybackSweepInterval
}

func (s *Service) playlistRequestTimeout() time.Duration {
	if s.playlistTimeout > 0 {
		return s.playlistTimeout
	}
	return defaultPlaylistTimeout
}

func (s *Service) subtitleRequestTimeout() time.Duration {
	if s.subtitleTimeout > 0 {
		return s.subtitleTimeout
	}
	return defaultSubtitleTimeout
}

func newOpaqueID() (string, error) {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func cleanupSnapshot(playback *jellyfinPlayback) activeEncodingCleanup {
	return activeEncodingCleanup{
		baseURL:       playback.baseURL,
		deviceID:      playback.deviceID,
		accessToken:   playback.accessToken,
		playSessionID: playback.encodingSessionID,
		remote:        playback.remote,
		proxy:         playback.proxy,
	}
}

// BrowserDirectPlayable reports whether the item's first media source can be
// handed straight to a browser video element without transcoding.
func (item CatalogItem) BrowserDirectPlayable() bool {
	switch strings.ToLower(strings.TrimSpace(item.Item.Container)) {
	case "mp4", "m4v", "mov", "webm":
	default:
		return false
	}
	if len(item.Item.Video) == 0 {
		return false
	}
	for _, stream := range item.Item.Video {
		switch strings.ToLower(strings.TrimSpace(stream.Codec)) {
		case "h264", "vp9", "av1":
		default:
			return false
		}
	}
	for _, stream := range item.Item.Audio {
		switch strings.ToLower(strings.TrimSpace(stream.Codec)) {
		case "aac", "mp3", "opus", "vorbis":
		default:
			return false
		}
	}
	return true
}

// DefaultAudioIndex picks the default audio stream, else the first audio
// stream, else zero so the HLS route still has a stable audio index.
func (item CatalogItem) DefaultAudioIndex() int {
	if len(item.Item.Audio) == 0 {
		return 0
	}
	for _, stream := range item.Item.Audio {
		if stream.Default {
			return stream.Index
		}
	}
	return item.Item.Audio[0].Index
}

func (s *Service) startPlaybackSweeperLocked() {
	if s.playbackClosed || s.playbackStop != nil {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.playbackStop = stop
	s.playbackDone = done
	interval := s.playbackSweepDuration()
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.pruneExpiredPlaybacks()
			}
		}
	}()
}

func (s *Service) reservePlayback(account string, connection Connection, library Library, itemID string, audioIndex int, quality, sourceID string) (string, error) {
	if err := s.pruneExpiredPlaybacks(); err != nil {
		return "", err
	}
	s.playbackMu.Lock()
	defer s.playbackMu.Unlock()
	if s.playbackClosed {
		return "", ErrNotFound
	}
	if s.playbacks == nil {
		s.playbacks = map[string]*jellyfinPlayback{}
	}
	activeForConnection := 0
	for _, playback := range s.playbacks {
		if playback.account == account && playback.connectionID == connection.ID {
			activeForConnection++
		}
	}
	if activeForConnection >= maximumStreamsPerConnection {
		return "", ErrTooManyStreams
	}
	reserved := false
	for {
		current := activeProcessPlaybacks.Load()
		if current >= maximumStreamsPerProcess {
			return "", ErrTooManyStreams
		}
		if activeProcessPlaybacks.CompareAndSwap(current, current+1) {
			reserved = true
			break
		}
	}
	if !reserved {
		return "", ErrTooManyStreams
	}
	id := ""
	for {
		generated, err := newOpaqueID()
		if err != nil {
			activeProcessPlaybacks.Add(-1)
			return "", ErrBadResponse
		}
		if _, exists := s.playbacks[generated]; !exists {
			id = generated
			break
		}
	}
	now := s.now()
	s.playbacks[id] = &jellyfinPlayback{
		id:           id,
		account:      account,
		connectionID: connection.ID,
		libraryID:    library.ID,
		itemID:       itemID,
		sourceID:     sourceID,
		audioIndex:   audioIndex,
		quality:      quality,
		baseURL:      connection.ServerURL,
		deviceID:     connection.DeviceID,
		accessToken:  connection.AccessToken,
		lastAccess:   now,
		resources:    map[string]jellyfinResource{},
		byURL:        map[string]string{},
	}
	s.startPlaybackSweeperLocked()
	return id, nil
}

// dropPlayback removes one playback and reports whether it was present. The
// caller optionally sends the best-effort ActiveEncodings cleanup.
func (s *Service) dropPlayback(id string, cleanup bool) {
	var snapshot activeEncodingCleanup
	removed := false
	s.playbackMu.Lock()
	if playback := s.playbacks[id]; playback != nil {
		snapshot = cleanupSnapshot(playback)
		delete(s.playbacks, id)
		activeProcessPlaybacks.Add(-1)
		removed = true
	}
	s.playbackMu.Unlock()
	if removed {
		if !cleanup {
			snapshot.playSessionID = ""
		}
		s.deleteActiveEncodings([]activeEncodingCleanup{snapshot})
	}
}

func (s *Service) pruneExpiredPlaybacks() error {
	now := s.now()
	idle := s.playbackIdleDuration()
	var expired []activeEncodingCleanup
	s.playbackMu.Lock()
	for id, playback := range s.playbacks {
		if now.Sub(playback.lastAccess) > idle {
			expired = append(expired, cleanupSnapshot(playback))
			delete(s.playbacks, id)
		}
	}
	if len(expired) > 0 {
		activeProcessPlaybacks.Add(-int64(len(expired)))
	}
	s.playbackMu.Unlock()
	if len(expired) > 0 {
		s.deleteActiveEncodings(expired)
	}
	return nil
}

func (s *Service) dropConnectionPlaybacks(account, connectionID string) {
	var dropped []activeEncodingCleanup
	s.playbackMu.Lock()
	for id, playback := range s.playbacks {
		if playback.account == account && playback.connectionID == connectionID {
			dropped = append(dropped, cleanupSnapshot(playback))
			delete(s.playbacks, id)
		}
	}
	if len(dropped) > 0 {
		activeProcessPlaybacks.Add(-int64(len(dropped)))
	}
	s.playbackMu.Unlock()
	s.deleteActiveEncodings(dropped)
}

// discardConnectionPlaybacks drops a connection's playbacks without any
// upstream cleanup request. It is used after Jellyfin rejected the token, so no
// further request carrying that token is sent.
func (s *Service) discardConnectionPlaybacks(account, connectionID string) {
	var dropped []activeEncodingCleanup
	s.playbackMu.Lock()
	for id, playback := range s.playbacks {
		if playback.account == account && playback.connectionID == connectionID {
			dropped = append(dropped, cleanupSnapshot(playback))
			delete(s.playbacks, id)
		}
	}
	if len(dropped) > 0 {
		activeProcessPlaybacks.Add(-int64(len(dropped)))
	}
	s.playbackMu.Unlock()
	for index := range dropped {
		dropped[index].playSessionID = ""
	}
	s.deleteActiveEncodings(dropped)
}

func (s *Service) dropAccountPlaybacks(account string) {
	var dropped []activeEncodingCleanup
	s.playbackMu.Lock()
	for id, playback := range s.playbacks {
		if playback.account == account {
			dropped = append(dropped, cleanupSnapshot(playback))
			delete(s.playbacks, id)
		}
	}
	if len(dropped) > 0 {
		activeProcessPlaybacks.Add(-int64(len(dropped)))
	}
	s.playbackMu.Unlock()
	s.deleteActiveEncodings(dropped)
}

func (s *Service) closePlaybacks() {
	var dropped []activeEncodingCleanup
	s.playbackMu.Lock()
	if s.playbackClosed {
		s.playbackMu.Unlock()
		return
	}
	s.playbackClosed = true
	stop, done := s.playbackStop, s.playbackDone
	s.playbackStop, s.playbackDone = nil, nil
	for id, playback := range s.playbacks {
		dropped = append(dropped, cleanupSnapshot(playback))
		delete(s.playbacks, id)
	}
	if len(dropped) > 0 {
		activeProcessPlaybacks.Add(-int64(len(dropped)))
	}
	s.playbackMu.Unlock()
	if stop != nil {
		close(stop)
	}
	if done != nil {
		<-done
	}
	s.deleteActiveEncodings(dropped)
}

func (s *Service) deleteActiveEncodings(playbacks []activeEncodingCleanup) {
	if len(playbacks) == 0 {
		return
	}
	for _, playback := range playbacks {
		if playback.proxy != nil {
			playback.proxy.Close()
		}
		if playback.remote != nil {
			playback.remote.Close()
		}
	}
	var wait sync.WaitGroup
	for _, playback := range playbacks {
		if strings.TrimSpace(playback.playSessionID) == "" {
			continue
		}
		wait.Add(1)
		go func(cleanup activeEncodingCleanup) {
			defer wait.Done()
			ctx, cancel := context.WithTimeout(context.Background(), activeEncodingTimeout)
			defer cancel()
			target := cleanup.baseURL + "/Videos/ActiveEncodings?DeviceId=" +
				url.QueryEscape(cleanup.deviceID) + "&PlaySessionId=" + url.QueryEscape(cleanup.playSessionID)
			request, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
			if err != nil {
				return
			}
			request.Header.Set("X-Emby-Authorization", AuthorizationHeader(cleanup.deviceID, s.client.version, cleanup.accessToken))
			response, err := s.client.httpClient.Do(request)
			if err != nil {
				return
			}
			_ = response.Body.Close()
		}(playback)
	}
	wait.Wait()
}

// StopPlayback ends this account's playbacks for one item and audio track,
// filtered by quality when the request names one and by sourceID when
// non-empty, and asks Jellyfin to stop their active encodings, best effort.
// Matching the audio track keeps a stop beacon for the previous playlist from
// deleting a playback just started for a newly chosen track. Stopping an
// unknown choice is a no-op so a racing player close stays harmless.
func (s *Service) StopPlayback(account, libraryID, itemID, sourceID string, audioIndex int, quality string) error {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || audioIndex < 0 {
		return ErrNotFound
	}
	quality = strings.TrimSpace(quality)
	if quality != "" {
		canonical, valid := canonicalQuality(quality)
		if !valid {
			return ErrNotFound
		}
		quality = canonical
	}
	var dropped []activeEncodingCleanup
	s.playbackMu.Lock()
	for id, playback := range s.playbacks {
		if playback.account == account && playback.connectionID == connection.ID &&
			playback.libraryID == library.ID && playback.itemID == itemID &&
			playback.audioIndex == audioIndex &&
			(quality == "" || playback.quality == quality) &&
			(sourceID == "" || playback.sourceID == sourceID) {
			dropped = append(dropped, cleanupSnapshot(playback))
			delete(s.playbacks, id)
		}
	}
	if len(dropped) > 0 {
		activeProcessPlaybacks.Add(-int64(len(dropped)))
	}
	s.playbackMu.Unlock()
	s.deleteActiveEncodings(dropped)
	return nil
}

func (s *Service) cachedPlaybackInfo(account string, connection Connection, libraryID, itemID, sourceID string) (mediaSourceID, playSessionID string) {
	_ = s.pruneExpiredPlaybacks()
	sourceID = strings.TrimSpace(sourceID)
	s.playbackMu.Lock()
	defer s.playbackMu.Unlock()
	var latest time.Time
	for _, playback := range s.playbacks {
		if playback.account != account || playback.connectionID != connection.ID ||
			playback.libraryID != libraryID || playback.itemID != itemID {
			continue
		}
		if sourceID != "" && playback.sourceID != sourceID {
			continue
		}
		if latest.IsZero() || playback.lastAccess.After(latest) {
			latest = playback.lastAccess
			mediaSourceID = playback.mediaSourceID
			playSessionID = playback.playSessionID
		}
	}
	if sourceID != "" {
		// A direct stream for an explicit version always names that source;
		// only reuse the transcode session when it belongs to the same source.
		return sourceID, strings.TrimSpace(playSessionID)
	}
	return strings.TrimSpace(mediaSourceID), strings.TrimSpace(playSessionID)
}

func canonicalQuality(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "high":
		return "high", true
	case "maximum":
		return "maximum", true
	case "medium":
		return "medium", true
	case "low":
		return "low", true
	default:
		return "", false
	}
}
