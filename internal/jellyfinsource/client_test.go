package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"mochil/internal/version"
)

func TestAuthenticateByNameHeaderBodyAndPathPrefix(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	var seenPath, seenMethod, seenAuth, seenContentType, seenUsername, seenPassword string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath, seenMethod = r.URL.Path, r.Method
		seenAuth = r.Header.Get("X-Emby-Authorization")
		seenContentType = r.Header.Get("Content-Type")
		var body struct {
			Username string `json:"Username"`
			Pw       string `json:"Pw"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode auth body: %v", err)
		}
		seenUsername, seenPassword = body.Username, body.Pw
		_, _ = io.WriteString(w, `{"AccessToken":"issued-token","User":{"Id":"user-1","Name":"Alice"}}`)
	}))
	defer server.Close()

	client := NewClient()
	result, err := client.AuthenticateByName(context.Background(), server.URL+"/jellyfin", "alice", "p@ssword", "device-123")
	if err != nil {
		t.Fatalf("AuthenticateByName: %v", err)
	}
	if result.AccessToken != "issued-token" || result.UserID != "user-1" || result.UserName != "Alice" {
		t.Fatalf("result = %#v", result)
	}
	if seenMethod != http.MethodPost || seenPath != "/jellyfin/Users/AuthenticateByName" {
		t.Fatalf("request = %s %s", seenMethod, seenPath)
	}
	wantHeader := fmt.Sprintf(`MediaBrowser Client="Mochil", Device="Mochil Server", DeviceId="device-123", Version="%s"`, version.Version)
	if seenAuth != wantHeader {
		t.Fatalf("auth header = %q, want %q", seenAuth, wantHeader)
	}
	if strings.Contains(seenAuth, "Token=") {
		t.Fatalf("sign-in header unexpectedly carried a token: %q", seenAuth)
	}
	if !strings.HasPrefix(seenContentType, "application/json") {
		t.Fatalf("content type = %q", seenContentType)
	}
	if seenUsername != "alice" || seenPassword != "p@ssword" {
		t.Fatalf("body = %q/%q", seenUsername, seenPassword)
	}
}

func TestAuthenticateByNameFailures(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"unauthorized", http.StatusUnauthorized, `{"error":"bad"}`, ErrUpstreamAuth},
		{"forbidden", http.StatusForbidden, ``, ErrUpstreamAuth},
		{"server error", http.StatusInternalServerError, `upstream failure`, ErrUpstreamResponse},
		{"malformed JSON", http.StatusOK, `not json`, ErrUpstreamResponse},
		{"missing token", http.StatusOK, `{"User":{"Id":"u"}}`, ErrUpstreamResponse},
		{"missing user", http.StatusOK, `{"AccessToken":"token"}`, ErrUpstreamResponse},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			}))
			defer server.Close()
			_, err := NewClient().AuthenticateByName(context.Background(), server.URL, "alice", "wrong", "device")
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if strings.Contains(err.Error(), "wrong") || strings.Contains(err.Error(), server.URL) {
				t.Fatalf("error leaked request detail: %v", err)
			}
		})
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	var secondHits atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		_, _ = io.WriteString(w, `{"AccessToken":"leaked","User":{"Id":"u"}}`)
	}))
	defer second.Close()
	var firstHits atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstHits.Add(1)
		http.Redirect(w, r, second.URL+"/landing", http.StatusFound)
	}))
	defer first.Close()
	_, err := NewClient().AuthenticateByName(context.Background(), first.URL, "alice", "secret", "device")
	if !errors.Is(err, ErrUpstreamRedirect) {
		t.Fatalf("error = %v, want ErrUpstreamRedirect", err)
	}
	if firstHits.Load() != 1 || secondHits.Load() != 0 {
		t.Fatalf("hits first=%d second=%d, want 1/0", firstHits.Load(), secondHits.Load())
	}
}

func TestLoopbackRejectedWithoutOperatorEscapeHatch(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "")
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, `{"AccessToken":"token","User":{"Id":"u"}}`)
	}))
	defer server.Close()
	client := NewClient()
	_, err := client.AuthenticateByName(context.Background(), server.URL, "alice", "secret", "device")
	if !errors.Is(err, ErrAddressBlocked) {
		t.Fatalf("error = %v, want ErrAddressBlocked", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked request reached the server %d times", hits.Load())
	}
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	if _, err := client.AuthenticateByName(context.Background(), server.URL, "alice", "secret", "device"); err != nil {
		t.Fatalf("allowed loopback request failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("allowed request hits = %d", hits.Load())
	}
}

func TestAddressAllowedBoundary(t *testing.T) {
	tests := []struct {
		ip       string
		loopback bool
		want     bool
	}{
		{"127.0.0.1", false, false},
		{"127.0.0.1", true, true},
		{"::1", false, false},
		{"::1", true, true},
		{"::ffff:127.0.0.1", false, false},
		{"::ffff:127.0.0.1", true, true},
		{"169.254.169.254", true, false},
		{"169.254.0.1", true, false},
		{"fe80::1", true, false},
		{"0.0.0.0", true, false},
		{"::", true, false},
		{"0.1.2.3", true, false},
		{"224.0.0.1", true, false},
		{"ff02::1", true, false},
		{"100.100.100.200", true, false},
		{"fd00:ec2::254", true, false},
		{"192.168.1.10", false, true},
		{"10.0.0.5", false, true},
		{"172.20.0.5", false, true},
		{"fc00::1", false, true},
		{"8.8.8.8", false, true},
	}
	for _, test := range tests {
		ip := net.ParseIP(test.ip)
		if got := addressAllowed(ip, test.loopback); got != test.want {
			t.Errorf("addressAllowed(%s, %v) = %v, want %v", test.ip, test.loopback, got, test.want)
		}
	}
}

func TestJSONResponseIsBounded(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", maximumJSONResponseBytes+1))
	}))
	defer server.Close()
	_, err := NewClient().AuthenticateByName(context.Background(), server.URL, "alice", "secret", "device")
	if !errors.Is(err, ErrUpstreamResponse) {
		t.Fatalf("error = %v, want ErrUpstreamResponse", err)
	}
}

func TestCurrentUserAndLogoutHeader(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	var authHeaders []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders = append(authHeaders, r.Header.Get("X-Emby-Authorization"))
		switch r.URL.Path {
		case "/Users/Me":
			_, _ = io.WriteString(w, `{"Id":"user-1","Name":"Alice"}`)
		case "/Sessions/Logout":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient()
	user, err := client.CurrentUser(context.Background(), server.URL, "device-1", "token-secret")
	if err != nil || user.UserID != "user-1" || user.UserName != "Alice" {
		t.Fatalf("CurrentUser = %#v, %v", user, err)
	}
	if err := client.Logout(context.Background(), server.URL, "device-1", "token-secret"); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if len(authHeaders) != 2 {
		t.Fatalf("headers = %#v", authHeaders)
	}
	for _, header := range authHeaders {
		if !strings.Contains(header, `DeviceId="device-1"`) || !strings.Contains(header, `Token="token-secret"`) {
			t.Fatalf("auth header = %q", header)
		}
	}
}
