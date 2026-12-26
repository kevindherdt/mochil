package jellyfinsource

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maximumArtworkBytes = 8 << 20
	artworkTimeout      = 12 * time.Second
)

// Artwork is one proxied image from Jellyfin, already bounded and checked to
// be an image response.
type Artwork struct {
	Data        []byte
	ContentType string
}

// Artwork fetches the poster or backdrop of one validated item id through the
// account's connection. No Jellyfin URL or token ever leaves this method.
func (s *Service) Artwork(ctx context.Context, account, libraryID, itemID, kind string) (Artwork, error) {
	connection, _, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return Artwork{}, ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	if !validIdentifier(itemID) {
		return Artwork{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return Artwork{}, err
	}
	release, err := s.artworkLimiter.acquire(ctx, unreachableKey(account, connection.ID), maximumArtworkConcurrency)
	if err != nil {
		return Artwork{}, err
	}
	defer release()
	upstreamPath := "/Items/" + url.PathEscape(itemID) + "/Images/Primary?maxHeight=440&quality=90"
	if kind == "backdrop" {
		upstreamPath = "/Items/" + url.PathEscape(itemID) + "/Images/Backdrop/0?maxWidth=960"
	}
	requestContext, cancel := context.WithTimeout(ctx, artworkTimeout)
	defer cancel()
	requestURL, err := url.Parse(connection.ServerURL + upstreamPath)
	if err != nil {
		return Artwork{}, ErrUnreachable
	}
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return Artwork{}, ErrUnreachable
	}
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	seenURLs := map[string]bool{requestURL.String(): true}
	redirectsFollowed := 0
	current := request
	for {
		originalRequest := redirectsFollowed == 0
		response, err := s.client.httpClient.Do(current)
		if err != nil {
			if errors.Is(err, ErrAddressBlocked) {
				return Artwork{}, ErrAddressNotAllowed
			}
			if originalRequest {
				s.store.SetUnreachable(account, connection.ID, true)
			}
			return Artwork{}, ErrUnreachable
		}
		if redirectStatus(response.StatusCode) {
			next, redirectErr := nextRedirectRequest(current, response, redirectsFollowed, seenURLs)
			_ = response.Body.Close()
			if redirectErr != nil {
				switch {
				case errors.Is(redirectErr, errRedirectBlocked):
					return Artwork{}, ErrAddressNotAllowed
				case errors.Is(redirectErr, errRedirectExhausted):
					return Artwork{}, ErrRedirect
				default:
					return Artwork{}, ErrBadResponse
				}
			}
			// A redirected hop is a plain GET: the Jellyfin auth header and any
			// cookies stay on the original request only.
			redirectsFollowed++
			current = next
			continue
		}
		if response.StatusCode >= 300 && response.StatusCode < 400 {
			_ = response.Body.Close()
			return Artwork{}, ErrRedirect
		}
		if originalRequest && (response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden) {
			_ = response.Body.Close()
			_ = s.store.SetNeedsReauth(account, connection.ID, true)
			return Artwork{}, ErrReauth
		}
		if response.StatusCode == http.StatusNotFound {
			_ = response.Body.Close()
			return Artwork{}, ErrNotFound
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			_ = response.Body.Close()
			return Artwork{}, ErrBadResponse
		}
		contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
		if !strings.HasPrefix(contentType, "image/") || len(contentType) <= len("image/") {
			_ = response.Body.Close()
			return Artwork{}, ErrBadResponse
		}
		data, readErr := io.ReadAll(io.LimitReader(response.Body, maximumArtworkBytes+1))
		_ = response.Body.Close()
		if readErr != nil {
			if originalRequest {
				s.store.SetUnreachable(account, connection.ID, true)
			}
			return Artwork{}, ErrUnreachable
		}
		if len(data) > maximumArtworkBytes {
			return Artwork{}, ErrBadResponse
		}
		return Artwork{Data: data, ContentType: contentType}, nil
	}
}
