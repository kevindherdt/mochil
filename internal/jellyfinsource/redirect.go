package jellyfinsource

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const maximumRedirects = 3

var (
	errRedirectExhausted = errors.New("redirect limit or loop")
	errRedirectBlocked   = errors.New("redirect target not allowed")
	errRedirectInvalid   = errors.New("redirect location invalid")
)

// redirectStatus reports whether a Jellyfin response redirect status is one
// the artwork and direct-stream paths are allowed to follow. Every other
// request path keeps refusing redirects.
func redirectStatus(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}

// allowedRedirectTarget applies the same URL rules as an initial Jellyfin
// server URL: http or https, no credentials embedded in the URL, a non-empty
// hostname, and no percent-encoded host. Resolved addresses are checked by the
// guarded transport at dial time, so a blocked target is never contacted.
func allowedRedirectTarget(target *url.URL) bool {
	if target == nil || target.Opaque != "" {
		return false
	}
	if target.User != nil || target.Host == "" || target.Hostname() == "" {
		return false
	}
	if strings.Contains(target.Host, "%") {
		return false
	}
	switch strings.ToLower(target.Scheme) {
	case "http", "https":
		target.Scheme = strings.ToLower(target.Scheme)
		return true
	default:
		return false
	}
}

// nextRedirectRequest resolves one redirect response under the shared rules.
// The next hop is a plain GET/HEAD matching the current method semantics,
// with Range and If-Range forwarded as the current request had them.
// Credentials and cookies are never copied to a redirected hop; only the
// original Jellyfin request carries them. Every hop is dialled through the
// guarded transport by the caller, and the Location is never included in an
// error.
func nextRedirectRequest(current *http.Request, response *http.Response, followed int, seenURLs map[string]bool) (*http.Request, error) {
	location := strings.TrimSpace(response.Header.Get("Location"))
	if location == "" {
		return nil, errRedirectExhausted
	}
	if followed >= maximumRedirects {
		return nil, errRedirectExhausted
	}
	reference, parseErr := url.Parse(location)
	if parseErr != nil {
		return nil, errRedirectInvalid
	}
	target := current.URL.ResolveReference(reference)
	if !allowedRedirectTarget(target) {
		return nil, errRedirectBlocked
	}
	target.Fragment = ""
	targetKey := target.String()
	if seenURLs[targetKey] {
		return nil, errRedirectExhausted
	}
	seenURLs[targetKey] = true
	method := http.MethodGet
	if current.Method == http.MethodHead {
		method = http.MethodHead
	}
	next, requestErr := http.NewRequestWithContext(current.Context(), method, targetKey, nil)
	if requestErr != nil {
		return nil, errRedirectInvalid
	}
	if value := current.Header.Get("Range"); value != "" {
		next.Header.Set("Range", value)
	}
	if value := current.Header.Get("If-Range"); value != "" {
		next.Header.Set("If-Range", value)
	}
	return next, nil
}
