package jellyfinsource

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var hlsURIAttribute = regexp.MustCompile(`(^|[,:])URI="([^"]*)"`)

// resolveJellyfinURL resolves a Jellyfin-returned URL against the configured
// server. Relative values (including leading-slash paths) keep a reverse-proxy
// path prefix, exactly like the Android client's jellyfinAbsoluteUrl.
func resolveJellyfinURL(baseURL, raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrUpstreamResponse
	}
	reference, err := url.Parse(raw)
	if err != nil || reference.Opaque != "" {
		return nil, ErrUpstreamResponse
	}
	if reference.Scheme != "" || reference.Host != "" {
		if reference.User != nil {
			return nil, ErrUpstreamResponse
		}
		if !strings.EqualFold(reference.Scheme, "http") && !strings.EqualFold(reference.Scheme, "https") {
			return nil, ErrUpstreamResponse
		}
		if reference.Host == "" {
			return nil, ErrUpstreamResponse
		}
		reference.Fragment = ""
		return reference, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" {
		return nil, ErrUpstreamResponse
	}
	basePrefix := strings.TrimRight(base.Path, "/")
	combined := path.Clean(basePrefix + "/" + strings.TrimLeft(reference.Path, "/"))
	if basePrefix != "" && combined != basePrefix && !strings.HasPrefix(combined, basePrefix+"/") {
		return nil, ErrUpstreamResponse
	}
	if !strings.HasPrefix(combined, "/") {
		combined = "/" + combined
	}
	resolved := &url.URL{
		Scheme:   strings.ToLower(base.Scheme),
		Host:     base.Host,
		Path:     combined,
		RawQuery: reference.RawQuery,
	}
	return resolved, nil
}

func originOf(value *url.URL) (string, bool) {
	if value == nil || value.User != nil || value.Opaque != "" {
		return "", false
	}
	scheme := strings.ToLower(value.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(value.Hostname())
	if host == "" {
		return "", false
	}
	port := value.Port()
	if port == "" {
		if scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}
	return scheme + "://" + net.JoinHostPort(host, port), true
}

func sameOrigin(left, right *url.URL) bool {
	leftOrigin, leftOK := originOf(left)
	rightOrigin, rightOK := originOf(right)
	return leftOK && rightOK && leftOrigin == rightOrigin
}

func credentialQueryKey(key string) bool {
	name := strings.ToLower(strings.TrimSpace(key))
	compact := strings.NewReplacer("_", "", "-", "").Replace(name)
	if compact == "" {
		return false
	}
	switch compact {
	case "apikey", "token", "accesstoken", "xembytoken", "authorization", "auth",
		"secret", "password", "pw", "key", "credential", "credentials":
		return true
	}
	if strings.Contains(compact, "token") || strings.Contains(compact, "secret") ||
		strings.Contains(compact, "password") || strings.Contains(compact, "apikey") ||
		strings.Contains(compact, "credential") {
		return true
	}
	return strings.HasSuffix(compact, "key")
}

func sanitizeJellyfinURL(input *url.URL) (*url.URL, error) {
	if input == nil || input.User != nil || input.Opaque != "" {
		return nil, ErrUpstreamResponse
	}
	scheme := strings.ToLower(input.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, ErrUpstreamResponse
	}
	if input.Host == "" || input.Hostname() == "" {
		return nil, ErrUpstreamResponse
	}
	clean := *input
	clean.Scheme = scheme
	clean.Fragment = ""
	clean.RawFragment = ""
	query := clean.Query()
	if len(query) > 0 {
		filtered := url.Values{}
		for key, values := range query {
			if credentialQueryKey(key) {
				continue
			}
			for _, value := range values {
				filtered.Add(key, value)
			}
		}
		clean.RawQuery = filtered.Encode()
	} else {
		clean.RawQuery = ""
	}
	return &clean, nil
}

func (s *Service) fetchPlaylist(ctx context.Context, connection Connection, upstream *url.URL) ([]byte, error) {
	baseParsed, err := url.Parse(connection.ServerURL)
	if err != nil {
		return nil, ErrUpstreamResponse
	}
	if !sameOrigin(upstream, baseParsed) {
		return nil, ErrUpstreamResponse
	}
	sanitized, err := sanitizeJellyfinURL(upstream)
	if err != nil {
		return nil, ErrUpstreamResponse
	}
	requestContext, cancel := context.WithTimeout(ctx, s.playlistRequestTimeout())
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, sanitized.String(), nil)
	if err != nil {
		return nil, ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/vnd.apple.mpegurl, application/x-mpegURL, */*")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	response, err := s.client.httpClient.Do(request)
	if err != nil {
		if errors.Is(err, ErrAddressBlocked) {
			return nil, ErrAddressBlocked
		}
		return nil, ErrUpstreamUnreachable
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return nil, ErrUpstreamRedirect
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return nil, ErrUpstreamAuth
	case response.StatusCode < 200 || response.StatusCode >= 300:
		return nil, ErrUpstreamResponse
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumPlaylistBytes+1))
	if err != nil {
		return nil, ErrUpstreamUnreachable
	}
	if len(data) > maximumPlaylistBytes {
		return nil, ErrUpstreamResponse
	}
	trimmed := bytes.TrimSpace(data)
	if !bytes.HasPrefix(trimmed, []byte("#EXTM3U")) {
		return nil, ErrUpstreamResponse
	}
	return data, nil
}

func hlsResourceExtension(upstreamPath string) string {
	lowered := strings.ToLower(upstreamPath)
	switch {
	case strings.HasSuffix(lowered, ".m3u8"):
		return "m3u8"
	case strings.HasSuffix(lowered, ".m4s"):
		return "m4s"
	default:
		return "ts"
	}
}

func (s *Service) rewritePlaylist(playbackID string, playlistURL *url.URL, data []byte, android bool) ([]byte, error) {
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
	baseURL, err := url.Parse(playback.baseURL)
	if err != nil {
		return nil, ErrUpstreamResponse
	}
	baseRoute := prefix + url.PathEscape(playback.libraryID) + "/" + url.PathEscape(playback.itemID) + "/" +
		strconv.Itoa(playback.audioIndex) + "/" + playback.quality + "/p/" + playback.id + "/"
	// A chosen version travels on every resource URL so the player's stop
	// beacon (which reuses the playlist URL) and segment fetches stay pinned to
	// the same MediaSource.
	routeQuery := ""
	if playback.sourceID != "" {
		routeQuery = "?source=" + url.QueryEscape(playback.sourceID)
	}
	newResources := map[string]jellyfinResource{}
	newByURL := map[string]string{}
	resourceIDFor := func(rawURI string) (string, error) {
		reference, parseErr := url.Parse(rawURI)
		if parseErr != nil || reference.Opaque != "" {
			return "", ErrUpstreamResponse
		}
		resolved := playlistURL.ResolveReference(reference)
		if !sameOrigin(resolved, baseURL) {
			return "", ErrUpstreamResponse
		}
		sanitized, sanitizeErr := sanitizeJellyfinURL(resolved)
		if sanitizeErr != nil {
			return "", ErrUpstreamResponse
		}
		key := sanitized.String()
		if existing, ok := playback.byURL[key]; ok {
			return baseRoute + existing + "." + playback.resources[existing].Ext + routeQuery, nil
		}
		if existing, ok := newByURL[key]; ok {
			return baseRoute + existing + "." + newResources[existing].Ext + routeQuery, nil
		}
		if len(playback.resources)+len(newResources) >= maximumResourcesPerPlayback {
			return "", ErrUpstreamResponse
		}
		var id string
		for {
			generated, idErr := newOpaqueID()
			if idErr != nil {
				return "", ErrUpstreamResponse
			}
			_, inExisting := playback.resources[generated]
			_, inNew := newResources[generated]
			if !inExisting && !inNew {
				id = generated
				break
			}
		}
		ext := hlsResourceExtension(sanitized.Path)
		newResources[id] = jellyfinResource{URL: key, Ext: ext}
		newByURL[key] = id
		return baseRoute + id + "." + ext + routeQuery, nil
	}

	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			out = append(out, line)
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if strings.Contains(line, `URI="`) {
				var rewriteErr error
				replaced := hlsURIAttribute.ReplaceAllStringFunc(line, func(match string) string {
					if rewriteErr != nil {
						return match
					}
					parts := hlsURIAttribute.FindStringSubmatch(match)
					if len(parts) != 3 {
						return match
					}
					if parts[2] == "" {
						return match
					}
					route, routeErr := resourceIDFor(parts[2])
					if routeErr != nil {
						rewriteErr = routeErr
						return match
					}
					return parts[1] + `URI="` + route + `"`
				})
				if rewriteErr != nil {
					return nil, rewriteErr
				}
				out = append(out, replaced)
			} else {
				out = append(out, line)
			}
			continue
		}
		route, routeErr := resourceIDFor(trimmed)
		if routeErr != nil {
			return nil, routeErr
		}
		out = append(out, route)
	}
	for id, resource := range newResources {
		playback.resources[id] = resource
	}
	for key, id := range newByURL {
		playback.byURL[key] = id
	}
	playback.lastAccess = s.now()
	rewritten := []byte(strings.Join(out, "\n"))
	if len(rewritten) > maximumPlaylistBytes {
		return nil, ErrUpstreamResponse
	}
	return rewritten, nil
}
