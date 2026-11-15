package web

import (
	"net/http"
	"strings"
)

// publicBase is the address other devices should use to reach this server. When public_url is
// configured it wins; otherwise the request's own host is used, so a plain LAN install can pair a TV
// without editing any configuration first. The value only travels back to the caller that already
// reached this server, so a spoofed Host cannot redirect anyone who is not already talking to it.
func (m *multiServer) publicBase(r *http.Request) string {
	if base := strings.TrimRight(strings.TrimSpace(m.cfg.PublicURL), "/"); base != "" {
		return base
	}
	if r == nil {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	// A reverse proxy terminates TLS, so trust the forwarded scheme only as far as it is a choice
	// between two values we would accept anyway.
	switch forwarded := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); forwarded {
	case "https":
		scheme = "https"
	case "http":
		scheme = "http"
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}
