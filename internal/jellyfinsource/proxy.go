package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// OpenDirectStream opens Jellyfin's own file stream for an item. The caller
// relays the returned response and must Close it. A non-empty sourceID pins
// the upstream request to that MediaSource and rejects an unknown id.
func (s *Service) OpenDirectStream(ctx context.Context, account, libraryID, itemID, sourceID, method, rangeHeader, ifRange string) (*ProxiedResponse, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return nil, ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || len(sourceID) > 512 {
		return nil, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return nil, err
	}
	if sourceID != "" {
		known, lookupErr := s.mediaSourceExists(ctx, account, connection, itemID, sourceID)
		if lookupErr != nil {
			return nil, s.recordCatalogueFailure(account, connection.ID, lookupErr)
		}
		if !known {
			return nil, ErrNotFound
		}
	}
	release, err := s.reserveDirectStream(account, connection.ID)
	if err != nil {
		return nil, err
	}
	mediaSourceID, playSessionID := s.cachedPlaybackInfo(account, connection, library.ID, itemID, sourceID)
	target := connection.ServerURL + "/Videos/" + url.PathEscape(itemID) + "/stream?static=true"
	if mediaSourceID != "" {
		target += "&MediaSourceId=" + url.QueryEscape(mediaSourceID)
	}
	if playSessionID != "" {
		target += "&PlaySessionId=" + url.QueryEscape(playSessionID)
	}
	if method != http.MethodHead {
		method = http.MethodGet
	}
	requestCtx, cancel := context.WithCancel(ctx)
	request, err := http.NewRequestWithContext(requestCtx, method, target, nil)
	if err != nil {
		cancel()
		release()
		return nil, ErrUpstreamUnreachable
	}
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	if rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}
	if ifRange != "" {
		request.Header.Set("If-Range", ifRange)
	}
	seenURLs := map[string]bool{request.URL.String(): true}
	redirectsFollowed := 0
	current := request
	for {
		originalRequest := redirectsFollowed == 0
		response, err := s.client.httpClient.Do(current)
		if err != nil {
			cancel()
			release()
			if errors.Is(err, ErrAddressBlocked) {
				return nil, ErrAddressNotAllowed
			}
			s.store.SetUnreachable(account, connection.ID, true)
			return nil, ErrUnreachable
		}
		if redirectStatus(response.StatusCode) {
			next, redirectErr := nextRedirectRequest(current, response, redirectsFollowed, seenURLs)
			_ = response.Body.Close()
			if redirectErr != nil {
				cancel()
				release()
				switch {
				case errors.Is(redirectErr, errRedirectBlocked):
					return nil, ErrAddressNotAllowed
				case errors.Is(redirectErr, errRedirectExhausted):
					return nil, ErrRedirect
				default:
					return nil, ErrBadResponse
				}
			}
			redirectsFollowed++
			current = next
			continue
		}
		switch {
		case originalRequest && (response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden):
			_ = response.Body.Close()
			cancel()
			release()
			_ = s.store.SetNeedsReauth(account, connection.ID, true)
			s.discardConnectionPlaybacks(account, connection.ID)
			return nil, ErrReauth
		case response.StatusCode >= 300 && response.StatusCode < 400:
			_ = response.Body.Close()
			cancel()
			release()
			return nil, ErrRedirect
		case response.StatusCode == http.StatusOK || response.StatusCode == http.StatusPartialContent || response.StatusCode == http.StatusRequestedRangeNotSatisfiable:
			return &ProxiedResponse{
				StatusCode: response.StatusCode,
				Header:     selectedStreamHeaders(response.Header, true),
				Body:       response.Body,
				cancel:     cancel,
				release:    release,
			}, nil
		case response.StatusCode >= 500:
			_ = response.Body.Close()
			cancel()
			release()
			return nil, ErrUnreachable
		default:
			_ = response.Body.Close()
			cancel()
			release()
			return nil, ErrBadResponse
		}
	}
}

// mediaSourceExists reports whether the item's Jellyfin MediaSources include
// sourceID. Direct streaming an explicit version must never silently fall back
// to another MediaSource.
func (s *Service) mediaSourceExists(ctx context.Context, account string, connection Connection, itemID, sourceID string) (bool, error) {
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, "/Users/"+url.PathEscape(connection.JellyfinUserID)+"/Items/"+url.PathEscape(itemID)+"?Fields=MediaSources")
	if err != nil {
		return false, err
	}
	var item itemDTO
	if json.Unmarshal(body, &item) != nil {
		return false, ErrUpstreamResponse
	}
	for _, source := range item.MediaSources {
		if strings.TrimSpace(source.ID) == sourceID {
			return true, nil
		}
	}
	return false, nil
}

func selectedStreamHeaders(source http.Header, includeLength bool) http.Header {
	selected := make(http.Header)
	for _, name := range []string{"Content-Type", "Content-Range", "Accept-Ranges"} {
		if value := source.Get(name); value != "" {
			selected.Set(name, value)
		}
	}
	if includeLength {
		if value := source.Get("Content-Length"); value != "" {
			selected.Set("Content-Length", value)
		}
	}
	return selected
}
