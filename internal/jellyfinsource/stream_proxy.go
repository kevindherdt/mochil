package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mochil/internal/video"
)

var (
	// ErrNotReady means the fallback HLS transcode has not produced the
	// requested segment yet (or its encoder failed).
	ErrNotReady = errors.New("Compatibility stream is not ready")
	// ErrTranscodeUnavailable means Mochil's video HLS store is not configured.
	ErrTranscodeUnavailable = errors.New("Video transcoding is unavailable")
	hlsRemoteSegment        = regexp.MustCompile(`^seg[0-9]{5}\.ts$`)
)

// streamProxy is a short-lived loopback HTTP server that feeds ffmpeg a
// Jellyfin direct stream. The Jellyfin auth header is injected here, so the
// access token never reaches ffmpeg's argv, a client URL, or a playlist.
type streamProxy struct {
	server        *http.Server
	listener      net.Listener
	path          string
	upstreamURL   string
	authorization string
	client        *Client
	account       string
	connectionID  string
	store         *Store

	authFailed atomic.Bool
	closeOnce  sync.Once
}

func (p *streamProxy) URL() string {
	return "http://" + p.listener.Addr().String() + p.path
}

func (p *streamProxy) AuthFailed() bool {
	return p.authFailed.Load()
}

func (p *streamProxy) Close() {
	if p == nil {
		return
	}
	p.closeOnce.Do(func() {
		_ = p.server.Close()
		_ = p.listener.Close()
	})
}

func (p *streamProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != p.path || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), r.Method, p.upstreamURL, nil)
	if err != nil {
		http.Error(w, "upstream request failed", http.StatusBadGateway)
		return
	}
	request.Header.Set("X-Emby-Authorization", p.authorization)
	if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}
	if ifRange := r.Header.Get("If-Range"); ifRange != "" {
		request.Header.Set("If-Range", ifRange)
	}
	seenURLs := map[string]bool{request.URL.String(): true}
	redirectsFollowed := 0
	current := request
	var response *http.Response
	for {
		response, err = p.client.httpClient.Do(current)
		if err != nil {
			http.Error(w, "upstream unreachable", http.StatusBadGateway)
			return
		}
		if !redirectStatus(response.StatusCode) {
			break
		}
		next, redirectErr := nextRedirectRequest(current, response, redirectsFollowed, seenURLs)
		_ = response.Body.Close()
		if redirectErr != nil {
			http.Error(w, "upstream redirect", http.StatusBadGateway)
			return
		}
		redirectsFollowed++
		current = next
	}
	defer response.Body.Close()
	originalRequest := redirectsFollowed == 0
	switch {
	case originalRequest && (response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden):
		p.authFailed.Store(true)
		_ = p.store.SetNeedsReauth(p.account, p.connectionID, true)
		http.Error(w, "upstream rejected sign-in", http.StatusBadGateway)
		return
	case response.StatusCode >= 300 && response.StatusCode < 400:
		http.Error(w, "upstream redirect", http.StatusBadGateway)
		return
	case response.StatusCode == http.StatusOK || response.StatusCode == http.StatusPartialContent || response.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		for _, name := range []string{"Content-Type", "Content-Range", "Accept-Ranges", "Content-Length"} {
			if value := response.Header.Get(name); value != "" {
				w.Header().Set(name, value)
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(response.StatusCode)
		if r.Method == http.MethodHead {
			return
		}
		flusher, _ := w.(http.Flusher)
		buffer := make([]byte, 64<<10)
		for {
			read, readErr := response.Body.Read(buffer)
			if read > 0 {
				if _, writeErr := w.Write(buffer[:read]); writeErr != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
			}
			if readErr != nil {
				return
			}
		}
	case response.StatusCode >= 500:
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	default:
		http.Error(w, "upstream bad response", http.StatusBadGateway)
		return
	}
}

func (s *Service) directStreamTarget(connection Connection, itemID, mediaSourceID, playSessionID string) string {
	target := connection.ServerURL + "/Videos/" + url.PathEscape(itemID) + "/stream?static=true"
	if mediaSourceID != "" {
		target += "&MediaSourceId=" + url.QueryEscape(mediaSourceID)
	}
	if playSessionID != "" {
		target += "&PlaySessionId=" + url.QueryEscape(playSessionID)
	}
	return target
}

func (s *Service) startDirectStreamProxy(account string, connection Connection, itemID, mediaSourceID, playSessionID string) (*streamProxy, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	routeID, err := newOpaqueID()
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	proxy := &streamProxy{
		listener:      listener,
		path:          "/stream/" + routeID,
		upstreamURL:   s.directStreamTarget(connection, itemID, mediaSourceID, playSessionID),
		authorization: AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken),
		client:        s.client,
		account:       account,
		connectionID:  connection.ID,
		store:         s.store,
	}
	proxy.server = &http.Server{
		Handler:           proxy,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = proxy.server.Serve(listener) }()
	return proxy, nil
}

// preflightDirectStream verifies the direct stream exists and is authorized
// before a fallback transcode starts, so 401/403/404/5xx map exactly like the
// Jellyfin HLS proxy errors. It reads no body.
func (s *Service) preflightDirectStream(ctx context.Context, connection Connection, itemID, mediaSourceID, playSessionID string) error {
	requestContext, cancel := context.WithTimeout(ctx, s.playlistRequestTimeout())
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet,
		s.directStreamTarget(connection, itemID, mediaSourceID, playSessionID), nil)
	if err != nil {
		return ErrUpstreamUnreachable
	}
	request.Header.Set("Range", "bytes=0-0")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	seenURLs := map[string]bool{request.URL.String(): true}
	redirectsFollowed := 0
	current := request
	for {
		originalRequest := redirectsFollowed == 0
		response, err := s.client.httpClient.Do(current)
		if err != nil {
			if errors.Is(err, ErrAddressBlocked) {
				return ErrAddressBlocked
			}
			return ErrUpstreamUnreachable
		}
		if redirectStatus(response.StatusCode) {
			next, redirectErr := nextRedirectRequest(current, response, redirectsFollowed, seenURLs)
			_ = response.Body.Close()
			if redirectErr != nil {
				switch {
				case errors.Is(redirectErr, errRedirectBlocked):
					return ErrAddressBlocked
				case errors.Is(redirectErr, errRedirectExhausted):
					return ErrUpstreamRedirect
				default:
					return ErrUpstreamResponse
				}
			}
			redirectsFollowed++
			current = next
			continue
		}
		_ = response.Body.Close()
		switch {
		case originalRequest && (response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden):
			return ErrUpstreamAuth
		case response.StatusCode >= 300 && response.StatusCode < 400:
			return ErrUpstreamRedirect
		case response.StatusCode == http.StatusOK || response.StatusCode == http.StatusPartialContent || response.StatusCode == http.StatusRequestedRangeNotSatisfiable:
			return nil
		case response.StatusCode >= 500:
			return ErrUpstreamUnreachable
		default:
			return ErrUpstreamResponse
		}
	}
}

func (s *Service) resolveFallbackSource(ctx context.Context, account string, connection Connection, itemID string, source mediaSourceDTO) (mediaSourceDTO, error) {
	if source.RunTimeTicks > 0 && len(source.MediaStreams) > 0 {
		return source, nil
	}
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, "/Users/"+url.PathEscape(connection.JellyfinUserID)+"/Items/"+url.PathEscape(itemID)+"?Fields=MediaSources,RunTimeTicks")
	if err != nil {
		return mediaSourceDTO{}, err
	}
	var item itemDTO
	if json.Unmarshal(body, &item) != nil {
		return mediaSourceDTO{}, ErrUpstreamResponse
	}
	var candidate *mediaSourceDTO
	for index := range item.MediaSources {
		if item.MediaSources[index].ID == source.ID {
			candidate = &item.MediaSources[index]
			break
		}
	}
	if candidate == nil && len(item.MediaSources) > 0 && strings.TrimSpace(source.ID) == "" {
		candidate = &item.MediaSources[0]
	}
	if candidate != nil {
		if len(source.MediaStreams) == 0 {
			source.MediaStreams = candidate.MediaStreams
		}
		if strings.TrimSpace(source.Container) == "" {
			source.Container = candidate.Container
		}
		if source.RunTimeTicks <= 0 {
			source.RunTimeTicks = candidate.RunTimeTicks
		}
	}
	if source.RunTimeTicks <= 0 {
		source.RunTimeTicks = item.RunTimeTicks
	}
	return source, nil
}

func fallbackVideoItem(library Library, itemID string, info playbackInfoResult, source mediaSourceDTO, audioIndex int) (video.Item, int, error) {
	if audioIndex < 0 {
		return video.Item{}, 0, ErrNotFound
	}
	videoStreams, audioStreams, _ := mediaStreamsFor(source)
	resolvedAudioIndex := audioIndex
	if len(audioStreams) > 0 {
		found := false
		for _, stream := range audioStreams {
			if stream.Index == audioIndex {
				found = true
				break
			}
		}
		if !found {
			// Stream indices differ between Jellyfin versions/sources (audio
			// often starts at 1 because index 0 is the video). Use the default
			// audio stream, else the first one, instead of failing playback.
			resolvedAudioIndex = audioStreams[0].Index
			for _, stream := range audioStreams {
				if stream.Default {
					resolvedAudioIndex = stream.Index
					break
				}
			}
		}
	}
	duration := float64(source.RunTimeTicks) / ticksPerSecond
	if duration <= 0 {
		return video.Item{}, 0, ErrUpstreamResponse
	}
	revision := strings.TrimSpace(info.MediaSourceID)
	if revision == "" {
		revision = itemID
	}
	return video.Item{
		ID:        itemID,
		LibraryID: library.ID,
		Container: strings.TrimSpace(source.Container),
		Duration:  duration,
		Revision:  revision,
		Video:     videoStreams,
		Audio:     audioStreams,
	}, resolvedAudioIndex, nil
}

func (s *Service) startRemotePlayback(ctx context.Context, account string, connection Connection, library Library, playbackID, itemID string, audioIndex int, quality string, info playbackInfoResult, android bool) (HLSPlaylist, error) {
	hls := s.videoHLS()
	if hls == nil {
		return HLSPlaylist{}, ErrTranscodeUnavailable
	}
	source, err := s.resolveFallbackSource(ctx, account, connection, itemID, info.Source)
	if err != nil {
		return HLSPlaylist{}, err
	}
	mediaItem, resolvedAudioIndex, err := fallbackVideoItem(library, itemID, info, source, audioIndex)
	if err != nil {
		return HLSPlaylist{}, err
	}
	if err := s.preflightDirectStream(ctx, connection, itemID, info.MediaSourceID, info.PlaySessionID); err != nil {
		return HLSPlaylist{}, err
	}
	proxy, err := s.startDirectStreamProxy(account, connection, itemID, info.MediaSourceID, info.PlaySessionID)
	if err != nil {
		return HLSPlaylist{}, ErrUpstreamUnreachable
	}
	remote, err := hls.StartRemote(proxy.URL(), mediaItem, resolvedAudioIndex, video.HLSQuality(quality))
	if err != nil {
		proxy.Close()
		return HLSPlaylist{}, ErrBadResponse
	}
	attached := false
	s.playbackMu.Lock()
	if playback := s.playbacks[playbackID]; playback != nil && !s.playbackClosed {
		playback.playSessionID = info.PlaySessionID
		playback.mediaSourceID = info.MediaSourceID
		playback.remote = remote
		playback.proxy = proxy
		playback.lastAccess = s.now()
		attached = true
	}
	s.playbackMu.Unlock()
	if !attached {
		proxy.Close()
		remote.Close()
		return HLSPlaylist{}, ErrNotFound
	}
	rewritten, err := s.rewriteRemotePlaylist(playbackID, remote.Playlist(), android)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return HLSPlaylist{}, ErrNotFound
		}
		return HLSPlaylist{}, ErrBadResponse
	}
	return HLSPlaylist{PlaybackID: playbackID, Data: rewritten}, nil
}

func (s *Service) rewriteRemotePlaylist(playbackID string, data []byte, android bool) ([]byte, error) {
	prefix := "/api/video-hls/"
	if android {
		prefix = "/api/android/v1/video-hls/"
	}
	s.playbackMu.Lock()
	defer s.playbackMu.Unlock()
	playback := s.playbacks[playbackID]
	if playback == nil {
		return nil, ErrNotFound
	}
	baseRoute := prefix + url.PathEscape(playback.libraryID) + "/" + url.PathEscape(playback.itemID) + "/" +
		strconv.Itoa(playback.audioIndex) + "/" + playback.quality + "/p/" + playback.id + "/"
	routeQuery := ""
	if playback.sourceID != "" {
		routeQuery = "?source=" + url.QueryEscape(playback.sourceID)
	}
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !hlsRemoteSegment.MatchString(trimmed) {
			out = append(out, line)
			continue
		}
		resource, exists := playback.byURL[trimmed]
		if !exists {
			if len(playback.resources) >= maximumResourcesPerPlayback {
				return nil, ErrUpstreamResponse
			}
			for {
				generated, err := newOpaqueID()
				if err != nil {
					return nil, ErrBadResponse
				}
				if _, used := playback.resources[generated]; !used {
					resource = generated
					break
				}
			}
			playback.resources[resource] = jellyfinResource{URL: trimmed, Ext: "ts"}
			playback.byURL[trimmed] = resource
		}
		out = append(out, baseRoute+resource+".ts"+routeQuery)
	}
	playback.lastAccess = s.now()
	// The synthetic VOD manifest and its segment count are generated by the
	// Mochil-side encoder (bounded by maximumResourcesPerPlayback), not fetched
	// from Jellyfin. Do not apply the upstream-playlist byte cap here: a normal
	// feature-length movie has thousands of rewritten segment routes and can
	// legitimately exceed maximumPlaylistBytes.
	return []byte(strings.Join(out, "\n")), nil
}

// dropRemoteReauth drops the playback and every playback of a connection whose
// token Jellyfin just rejected, without sending another upstream request. The
// caller must not launch another fallback encoder for a rejected token.
func (s *Service) dropRemoteReauth(playbackID, account, connectionID string) error {
	s.dropPlayback(playbackID, false)
	s.discardConnectionPlaybacks(account, connectionID)
	return ErrReauth
}

func remoteSegmentNumber(name string) (int, bool) {
	if !hlsRemoteSegment.MatchString(name) {
		return 0, false
	}
	value, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "seg"), ".ts"))
	if err != nil {
		return 0, false
	}
	return value, true
}

func (s *Service) openRemoteMedia(playbackID, account, connectionID string, remote *video.RemoteHLS, proxy *streamProxy, segmentName string) (*ProxiedResponse, error) {
	file, mediaType, err := remote.Open(segmentName)
	if err != nil {
		if proxy != nil && proxy.AuthFailed() {
			return nil, s.dropRemoteReauth(playbackID, account, connectionID)
		}
		return nil, ErrNotReady
	}
	header := make(http.Header)
	header.Set("Content-Type", mediaType)
	header.Set("Accept-Ranges", "bytes")
	return &ProxiedResponse{
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       file,
	}, nil
}
