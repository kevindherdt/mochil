package jellyfinsource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"mochil/internal/version"
)

const (
	maximumJSONResponseBytes = 8 << 20
	requestTimeout           = 15 * time.Second
	logoutTimeout            = 2 * time.Second
)

var (
	// ErrUpstreamAuth means Jellyfin answered 401 or 403.
	ErrUpstreamAuth = errors.New("jellyfin rejected the sign-in")
	// ErrUpstreamRedirect means Jellyfin answered with a 3xx that this path does
	// not follow, or exceeded the redirect limit.
	ErrUpstreamRedirect = errors.New("jellyfin returned a redirect")
	// ErrUpstreamResponse means a malformed or otherwise unsuccessful response.
	ErrUpstreamResponse = errors.New("jellyfin returned an unexpected response")
	// ErrUpstreamUnreachable means dial, TLS or response reading failed.
	ErrUpstreamUnreachable = errors.New("jellyfin could not be reached")
	// ErrAddressBlocked means the resolved address is outside the SSRF boundary.
	ErrAddressBlocked = errors.New("jellyfin address blocked")
)

// Client is the server-side Jellyfin HTTP client used for sign-in, token checks
// and best-effort logout. Every request targets only the normalized server URL
// supplied by this account; no upstream URL is ever accepted from a response.
type Client struct {
	httpClient *http.Client
	version    string
}

// userAgentTransport stamps every upstream Jellyfin request with Mochil's own
// User-Agent. Go's default "Go-http-client/1.1" is blocked by the Cloudflare
// WAF in front of some signed stream proxy URLs.
type userAgentTransport struct {
	base      http.RoundTripper
	userAgent string
}

func (t userAgentTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Header.Get("User-Agent") == "" {
		request = request.Clone(request.Context())
		request.Header.Set("User-Agent", t.userAgent)
	}
	return t.base.RoundTrip(request)
}

// NewClient builds a client with the SSRF-safe transport and no proxy.
func NewClient() *Client {
	clientVersion := version.Version
	return &Client{
		httpClient: &http.Client{
			Transport: userAgentTransport{
				base:      newSafeTransport(),
				userAgent: "Mochil/" + clientVersion,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		version: clientVersion,
	}
}

func newSafeTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialSafe(ctx, dialer, network, address, loopbackAllowed())
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

func loopbackAllowed() bool {
	return os.Getenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK") == "1"
}

func dialSafe(ctx context.Context, dialer *net.Dialer, network, address string, allowLoopback bool) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return nil, ErrUpstreamUnreachable
	}
	if strings.Contains(host, "%") {
		return nil, ErrAddressBlocked
	}
	var candidates []net.IP
	if literal := net.ParseIP(host); literal != nil {
		candidates = []net.IP{literal}
	} else {
		addresses, lookupErr := net.DefaultResolver.LookupIPAddr(ctx, host)
		if lookupErr != nil {
			return nil, ErrUpstreamUnreachable
		}
		for _, entry := range addresses {
			candidates = append(candidates, entry.IP)
		}
	}
	if len(candidates) == 0 {
		return nil, ErrUpstreamUnreachable
	}
	for _, ip := range candidates {
		if !addressAllowed(ip, allowLoopback) {
			return nil, ErrAddressBlocked
		}
	}
	var lastErr error
	for _, ip := range candidates {
		connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, ErrUpstreamUnreachable
	}
	return nil, ErrUpstreamUnreachable
}

var blockedMetadataIPs = []net.IP{
	net.ParseIP("169.254.169.254"),
	net.ParseIP("169.254.170.2"),
	net.ParseIP("100.100.100.200"),
	net.ParseIP("fd00:ec2::254"),
}

// addressAllowed allows private/LAN addresses (the home Jellyfin use case) and
// rejects loopback (unless the operator escape hatch is on), link-local
// including cloud metadata, unspecified, broadcast, multicast and documented
// metadata addresses. IPv4-mapped IPv6 forms are judged as IPv4.
func addressAllowed(ip net.IP, allowLoopback bool) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() {
		return allowLoopback
	}
	if ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 0 || v4.Equal(net.IPv4bcast) {
			return false
		}
	}
	for _, blocked := range blockedMetadataIPs {
		if blocked != nil && ip.Equal(blocked) {
			return false
		}
	}
	return true
}

func sanitizeHeaderValue(value string) string {
	return strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(value)
}

// AuthorizationHeader builds Jellyfin's X-Emby-Authorization value. The token
// is appended only after sign-in; it travels in the header, never a URL.
func AuthorizationHeader(deviceID, clientVersion, token string) string {
	header := fmt.Sprintf(`MediaBrowser Client="Mochil", Device="Mochil Server", DeviceId="%s", Version="%s"`,
		sanitizeHeaderValue(deviceID), sanitizeHeaderValue(clientVersion))
	if strings.TrimSpace(token) != "" {
		header += fmt.Sprintf(`, Token="%s"`, sanitizeHeaderValue(token))
	}
	return header
}

// AuthResult is what a Jellyfin sign-in or token check returned.
type AuthResult struct {
	AccessToken string
	UserID      string
	UserName    string
}

type authResponse struct {
	AccessToken string `json:"AccessToken"`
	User        struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	} `json:"User"`
}

type userResponse struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// AuthenticateByName performs the password sign-in. The password is sent once
// in the JSON body and never stored or included in an error.
func (c *Client) AuthenticateByName(ctx context.Context, base, username, password, deviceID string) (AuthResult, error) {
	payload, err := json.Marshal(struct {
		Username string `json:"Username"`
		Pw       string `json:"Pw"`
	}{Username: username, Pw: password})
	if err != nil {
		return AuthResult{}, ErrUpstreamResponse
	}
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodPost, base+"/Users/AuthenticateByName", bytes.NewReader(payload))
	if err != nil {
		return AuthResult{}, ErrUpstreamUnreachable
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, ""))

	body, err := c.doJSON(request)
	if err != nil {
		return AuthResult{}, err
	}
	var decoded authResponse
	if json.Unmarshal(body, &decoded) != nil || strings.TrimSpace(decoded.AccessToken) == "" || strings.TrimSpace(decoded.User.ID) == "" {
		return AuthResult{}, ErrUpstreamResponse
	}
	return AuthResult{
		AccessToken: strings.TrimSpace(decoded.AccessToken),
		UserID:      strings.TrimSpace(decoded.User.ID),
		UserName:    strings.TrimSpace(decoded.User.Name),
	}, nil
}

// CurrentUser checks the stored token against Jellyfin's /Users/Me endpoint.
func (c *Client) CurrentUser(ctx context.Context, base, deviceID, token string) (AuthResult, error) {
	if strings.TrimSpace(token) == "" {
		return AuthResult{}, ErrUpstreamAuth
	}
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, base+"/Users/Me", nil)
	if err != nil {
		return AuthResult{}, ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, token))
	body, err := c.doJSON(request)
	if err != nil {
		return AuthResult{}, err
	}
	var decoded userResponse
	if json.Unmarshal(body, &decoded) != nil || strings.TrimSpace(decoded.ID) == "" {
		return AuthResult{}, ErrUpstreamResponse
	}
	return AuthResult{UserID: strings.TrimSpace(decoded.ID), UserName: strings.TrimSpace(decoded.Name)}, nil
}

// AuthenticateWithQuickConnect exchanges an approved Quick Connect secret for
// an access token. The secret is sent once in the JSON body; no token is sent
// in the header because the approved secret is the credential.
func (c *Client) AuthenticateWithQuickConnect(ctx context.Context, base, secret, deviceID string) (AuthResult, error) {
	if strings.TrimSpace(secret) == "" {
		return AuthResult{}, ErrUpstreamResponse
	}
	payload, err := json.Marshal(struct {
		Secret string `json:"Secret"`
	}{Secret: secret})
	if err != nil {
		return AuthResult{}, ErrUpstreamResponse
	}
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodPost, base+"/Users/AuthenticateWithQuickConnect", bytes.NewReader(payload))
	if err != nil {
		return AuthResult{}, ErrUpstreamUnreachable
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, ""))
	body, err := c.doJSON(request)
	if err != nil {
		return AuthResult{}, err
	}
	var decoded authResponse
	if json.Unmarshal(body, &decoded) != nil || strings.TrimSpace(decoded.AccessToken) == "" || strings.TrimSpace(decoded.User.ID) == "" {
		return AuthResult{}, ErrUpstreamResponse
	}
	return AuthResult{
		AccessToken: strings.TrimSpace(decoded.AccessToken),
		UserID:      strings.TrimSpace(decoded.User.ID),
		UserName:    strings.TrimSpace(decoded.User.Name),
	}, nil
}

// InitiateQuickConnect asks Jellyfin for a pairing code and its secret. The
// secret must stay on the server; only the display code reaches a browser.
func (c *Client) InitiateQuickConnect(ctx context.Context, base, deviceID string) (code, secret string, err error) {
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, base+"/QuickConnect/Initiate", nil)
	if err != nil {
		return "", "", ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, ""))
	body, err := c.doJSON(request)
	if err != nil {
		return "", "", err
	}
	var decoded struct {
		Code   string `json:"Code"`
		Secret string `json:"Secret"`
	}
	if json.Unmarshal(body, &decoded) != nil {
		return "", "", ErrUpstreamResponse
	}
	code = strings.TrimSpace(decoded.Code)
	secret = strings.TrimSpace(decoded.Secret)
	if code == "" || secret == "" {
		return "", "", ErrUpstreamResponse
	}
	return code, secret, nil
}

// QuickConnectPoll asks whether the user has approved the pending code. Jellyfin
// requires the secret as the single query parameter on this one endpoint; it is
// never put in a URL path, response or error message.
func (c *Client) QuickConnectPoll(ctx context.Context, base, secret, deviceID string) (bool, error) {
	if strings.TrimSpace(secret) == "" {
		return false, ErrUpstreamResponse
	}
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	target := base + "/QuickConnect/Connect?secret=" + url.QueryEscape(secret)
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, target, nil)
	if err != nil {
		return false, ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, ""))
	body, err := c.doJSON(request)
	if err != nil {
		return false, err
	}
	var decoded struct {
		Authenticated bool `json:"Authenticated"`
	}
	if json.Unmarshal(body, &decoded) != nil {
		return false, ErrUpstreamResponse
	}
	return decoded.Authenticated, nil
}

// Logout asks Jellyfin to end the session for a token. Callers treat every
// failure as ignored (best-effort cleanup on connection/account removal).
func (c *Client) Logout(ctx context.Context, base, deviceID, token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	requestContext, cancel := context.WithTimeout(ctx, logoutTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodPost, base+"/Sessions/Logout", nil)
	if err != nil {
		return ErrUpstreamUnreachable
	}
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, token))
	_, err = c.doJSON(request)
	return err
}

func (c *Client) doJSON(request *http.Request) ([]byte, error) {
	response, err := c.httpClient.Do(request)
	if err != nil {
		if errors.Is(err, ErrAddressBlocked) {
			return nil, ErrAddressBlocked
		}
		return nil, ErrUpstreamUnreachable
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return nil, ErrUpstreamRedirect
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, ErrUpstreamAuth
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, ErrUpstreamResponse
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumJSONResponseBytes+1))
	if err != nil {
		return nil, ErrUpstreamUnreachable
	}
	if len(body) > maximumJSONResponseBytes {
		return nil, ErrUpstreamResponse
	}
	return body, nil
}
