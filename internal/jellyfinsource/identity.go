package jellyfinsource

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/url"
	"strings"
)

// NormalizeURL stores a Jellyfin address the way every request composes it:
// lowercased scheme/host, no credentials, query or fragment, no trailing slash,
// and a reverse-proxy path prefix preserved.
func NormalizeURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidURL
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Opaque != "" {
		return "", ErrInvalidURL
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrInvalidURL
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return "", ErrInvalidURL
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawFragment != "" || strings.Contains(trimmed, "#") {
		return "", ErrInvalidURLAuthority
	}
	if strings.Contains(parsed.Host, "%") {
		return "", ErrInvalidURL
	}
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	normalized := &url.URL{
		Scheme: scheme,
		Host:   host,
		Path:   strings.TrimRight(parsed.Path, "/"),
	}
	return normalized.String(), nil
}

func normalizedHost(normalizedURL string) string {
	parsed, err := url.Parse(normalizedURL)
	if err != nil || parsed.Hostname() == "" {
		return normalizedURL
	}
	return strings.ToLower(parsed.Hostname())
}

// ConnectionID is stable across re-sign-ins: first 20 hex chars of
// sha256(accountID \0 normalizedServerURL \0 jellyfinUserID).
func ConnectionID(accountID, normalizedServerURL, jellyfinUserID string) string {
	sum := sha256.Sum256([]byte(accountID + "\x00" + normalizedServerURL + "\x00" + jellyfinUserID))
	return hex.EncodeToString(sum[:10])
}

func newDeviceID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}
