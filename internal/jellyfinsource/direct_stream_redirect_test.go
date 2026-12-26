package jellyfinsource

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"mochil/internal/version"
)

type directRedirectTarget struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []recordedRequest
}

func newDirectRedirectTarget(t *testing.T, body []byte) *directRedirectTarget {
	t.Helper()
	if body == nil {
		body = []byte("0123456789abcdefghij")
	}
	target := &directRedirectTarget{}
	target.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record := recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()}
		target.mu.Lock()
		target.requests = append(target.requests, record)
		target.mu.Unlock()
		servePlaybackBytes(w, r, body, "video/mp4")
	}))
	t.Cleanup(target.server.Close)
	return target
}

func (d *directRedirectTarget) snapshot() []recordedRequest {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]recordedRequest, len(d.requests))
	copy(out, d.requests)
	return out
}

func newDirectRedirectServer(t *testing.T, location string, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		w.Header().Set("Location", location)
		http.SetCookie(w, &http.Cookie{Name: "jellyfin-session", Value: "upstream-cookie", Path: "/"})
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(server.Close)
	return server
}

func assertMochilUserAgent(t *testing.T, label, value string) {
	t.Helper()
	want := "Mochil/" + version.Version
	if value != want {
		t.Fatalf("%s User-Agent = %q, want %q", label, value, want)
	}
	if value == "" || strings.HasPrefix(value, "Go-http-client") {
		t.Fatalf("%s User-Agent is empty or the Go default: %q", label, value)
	}
}

func assertNoForwardedCredentials(t *testing.T, label string, header http.Header) {
	t.Helper()
	if value := header.Get("X-Emby-Authorization"); value != "" {
		t.Fatalf("%s received X-Emby-Authorization = %q", label, value)
	}
	if value := header.Get("Cookie"); value != "" {
		t.Fatalf("%s received Cookie = %q", label, value)
	}
}

func TestDirectStreamRedirectFollowsSignedTargetAndDropsCredentials(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("preflight", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, nil)
		fake.directLocation = target.server.URL + "/api/v1/proxy/e.signed?via=jellyfin"
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}

		if err := service.preflightDirectStream(context.Background(), connection, "movie-1", "", ""); err != nil {
			t.Fatalf("preflight redirect: %v", err)
		}
		original := fake.snapshotRequests("direct")
		if len(original) != 1 {
			t.Fatalf("original direct requests = %d, want 1", len(original))
		}
		if headerValue(original[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
			t.Fatalf("original direct request lost auth header: %q", original[0].Header.Get("X-Emby-Authorization"))
		}
		if original[0].Header.Get("Range") != "bytes=0-0" {
			t.Fatalf("original preflight Range = %q", original[0].Header.Get("Range"))
		}
		assertMochilUserAgent(t, "original Jellyfin direct request", original[0].Header.Get("User-Agent"))

		redirected := target.snapshot()
		if len(redirected) != 1 {
			t.Fatalf("redirected target requests = %d, want 1", len(redirected))
		}
		if redirected[0].Method != http.MethodGet || redirected[0].Path != "/api/v1/proxy/e.signed" || redirected[0].Query.Get("via") != "jellyfin" {
			t.Fatalf("redirected target request = %#v", redirected[0])
		}
		if redirected[0].Header.Get("Range") != "bytes=0-0" {
			t.Fatalf("redirected target Range = %q", redirected[0].Header.Get("Range"))
		}
		assertNoForwardedCredentials(t, "redirected target", redirected[0].Header)
		assertMochilUserAgent(t, "redirected target", redirected[0].Header.Get("User-Agent"))
	})

	t.Run("open direct stream GET", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, []byte("0123456789abcdefghij"))
		fake.directLocation = target.server.URL + "/signed/stream.mkv?via=jellyfin"
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

		response, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodGet, "bytes=5-9", "etag-1")
		if err != nil {
			t.Fatalf("redirected direct stream: %v", err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Close()
		if response.StatusCode != http.StatusPartialContent || string(body) != "56789" ||
			response.Header.Get("Content-Range") != "bytes 5-9/20" || response.Header.Get("Content-Length") != "5" {
			t.Fatalf("redirected direct stream = %d %q %#v", response.StatusCode, body, response.Header)
		}

		original := fake.snapshotRequests("direct")
		if len(original) != 1 {
			t.Fatalf("original direct requests = %d, want 1", len(original))
		}
		if headerValue(original[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
			t.Fatalf("original direct request lost auth header: %q", original[0].Header.Get("X-Emby-Authorization"))
		}
		if original[0].Header.Get("Range") != "bytes=5-9" || original[0].Header.Get("If-Range") != "etag-1" {
			t.Fatalf("original direct range headers = %#v", original[0].Header)
		}
		assertMochilUserAgent(t, "original Jellyfin direct request", original[0].Header.Get("User-Agent"))

		redirected := target.snapshot()
		if len(redirected) != 1 {
			t.Fatalf("redirected target requests = %d, want 1", len(redirected))
		}
		if redirected[0].Method != http.MethodGet || redirected[0].Header.Get("Range") != "bytes=5-9" ||
			redirected[0].Header.Get("If-Range") != "etag-1" {
			t.Fatalf("redirected target range request = %#v", redirected[0])
		}
		assertNoForwardedCredentials(t, "redirected target", redirected[0].Header)
		assertMochilUserAgent(t, "redirected target", redirected[0].Header.Get("User-Agent"))
	})

	t.Run("open direct stream HEAD", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, nil)
		fake.directLocation = target.server.URL + "/signed/head.mkv"
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

		response, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodHead, "", "")
		if err != nil {
			t.Fatalf("redirected HEAD direct stream: %v", err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Close()
		if response.StatusCode != http.StatusOK || len(body) != 0 {
			t.Fatalf("redirected HEAD direct stream = %d %q", response.StatusCode, body)
		}
		original := fake.snapshotRequests("direct")
		if len(original) != 1 || original[0].Method != http.MethodHead {
			t.Fatalf("original direct HEAD requests = %#v", original)
		}
		redirected := target.snapshot()
		if len(redirected) != 1 || redirected[0].Method != http.MethodHead {
			t.Fatalf("redirected target HEAD requests = %#v", redirected)
		}
		assertNoForwardedCredentials(t, "redirected HEAD target", redirected[0].Header)
		assertMochilUserAgent(t, "redirected HEAD target", redirected[0].Header.Get("User-Agent"))
	})

	t.Run("stream proxy follows redirect on every fetch", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, []byte("0123456789abcdefghij"))
		fake.directLocation = target.server.URL + "/signed/proxy.mkv?via=jellyfin"
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}
		proxy, err := service.startDirectStreamProxy("acct", connection, "movie-1", "ms-movie-1", "ps-1")
		if err != nil {
			t.Fatalf("start direct stream proxy: %v", err)
		}
		defer proxy.Close()

		fetches := []struct {
			rangeHeader string
			wantBody    string
		}{
			{"bytes=5-9", "56789"},
			{"bytes=10-14", "abcde"},
		}
		for _, fetch := range fetches {
			request, err := http.NewRequest(http.MethodGet, proxy.URL(), nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Range", fetch.rangeHeader)
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatalf("fetch loopback proxy range %q: %v", fetch.rangeHeader, err)
			}
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if response.StatusCode != http.StatusPartialContent || string(body) != fetch.wantBody {
				t.Fatalf("loopback proxy range %q = %d %q", fetch.rangeHeader, response.StatusCode, body)
			}
		}

		original := fake.snapshotRequests("direct")
		if len(original) != len(fetches) {
			t.Fatalf("original direct requests = %d, want %d", len(original), len(fetches))
		}
		redirected := target.snapshot()
		if len(redirected) != len(fetches) {
			t.Fatalf("redirected target requests = %d, want %d", len(redirected), len(fetches))
		}
		for index, fetch := range fetches {
			if headerValue(original[index].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
				t.Fatalf("original proxy request %d lost auth header: %q", index, original[index].Header.Get("X-Emby-Authorization"))
			}
			if original[index].Header.Get("Range") != fetch.rangeHeader {
				t.Fatalf("original proxy request %d Range = %q", index, original[index].Header.Get("Range"))
			}
			assertMochilUserAgent(t, "original Jellyfin proxy request", original[index].Header.Get("User-Agent"))
			if redirected[index].Method != http.MethodGet || redirected[index].Header.Get("Range") != fetch.rangeHeader {
				t.Fatalf("redirected proxy request %d = %#v", index, redirected[index])
			}
			assertNoForwardedCredentials(t, "redirected proxy target", redirected[index].Header)
			assertMochilUserAgent(t, "redirected proxy target", redirected[index].Header.Get("User-Agent"))
		}
	})
}

func TestDirectStreamRedirectChainLimits(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("three hops accepted", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, []byte("0123456789abcdefghij"))
		hop2 := newDirectRedirectServer(t, target.server.URL+"/final/stream.mkv", nil)
		hop1 := newDirectRedirectServer(t, hop2.URL+"/hop2", nil)
		fake.directLocation = hop1.URL + "/hop1"
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}

		if err := service.preflightDirectStream(context.Background(), connection, "movie-1", "", ""); err != nil {
			t.Fatalf("three-hop preflight: %v", err)
		}
		redirected := target.snapshot()
		if len(redirected) != 1 {
			t.Fatalf("third-hop target requests = %d, want 1", len(redirected))
		}
		if redirected[0].Header.Get("Range") != "bytes=0-0" {
			t.Fatalf("third-hop Range = %q", redirected[0].Header.Get("Range"))
		}
		assertNoForwardedCredentials(t, "third-hop target", redirected[0].Header)
		assertMochilUserAgent(t, "third-hop target", redirected[0].Header.Get("User-Agent"))
	})

	t.Run("four hops rejected", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, nil)
		hop3 := newDirectRedirectServer(t, target.server.URL+"/final/stream.mkv", nil)
		hop2 := newDirectRedirectServer(t, hop3.URL+"/hop3", nil)
		hop1 := newDirectRedirectServer(t, hop2.URL+"/hop2", nil)
		fake.directLocation = hop1.URL + "/hop1"
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}

		err := service.preflightDirectStream(context.Background(), connection, "movie-1", "", "")
		if !errors.Is(err, ErrUpstreamRedirect) {
			t.Fatalf("four-hop preflight error = %v, want ErrUpstreamRedirect", err)
		}
		if len(target.snapshot()) != 0 {
			t.Fatalf("fourth redirect target was contacted %d times", len(target.snapshot()))
		}
	})

	t.Run("open direct stream rejects four hops", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, nil)
		hop3 := newDirectRedirectServer(t, target.server.URL+"/final/stream.mkv", nil)
		hop2 := newDirectRedirectServer(t, hop3.URL+"/hop3", nil)
		hop1 := newDirectRedirectServer(t, hop2.URL+"/hop2", nil)
		fake.directLocation = hop1.URL + "/hop1"
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

		if _, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodGet, "", ""); !errors.Is(err, ErrRedirect) {
			t.Fatalf("four-hop direct stream error = %v, want ErrRedirect", err)
		}
		if len(target.snapshot()) != 0 {
			t.Fatalf("fourth redirect target was contacted %d times", len(target.snapshot()))
		}
	})

	t.Run("stream proxy rejects four hops", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, nil)
		hop3 := newDirectRedirectServer(t, target.server.URL+"/final/stream.mkv", nil)
		hop2 := newDirectRedirectServer(t, hop3.URL+"/hop3", nil)
		hop1 := newDirectRedirectServer(t, hop2.URL+"/hop2", nil)
		fake.directLocation = hop1.URL + "/hop1"
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}
		proxy, err := service.startDirectStreamProxy("acct", connection, "movie-1", "", "")
		if err != nil {
			t.Fatalf("start direct stream proxy: %v", err)
		}
		defer proxy.Close()

		response, err := http.Get(proxy.URL())
		if err != nil {
			t.Fatalf("fetch loopback proxy: %v", err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusBadGateway {
			t.Fatalf("four-hop proxy status = %d, want 502", response.StatusCode)
		}
		if len(target.snapshot()) != 0 {
			t.Fatalf("fourth redirect target was contacted %d times", len(target.snapshot()))
		}
		if proxy.AuthFailed() {
			t.Fatal("four-hop redirect flagged auth failure")
		}
	})
}

func TestDirectStreamRedirectToBlockedTargetIsRefusedAndNeverContacted(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("link-local metadata address", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directLocation = "http://169.254.169.254/latest/meta-data/?marker=hidden-location"
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}

		err := service.preflightDirectStream(context.Background(), connection, "movie-1", "", "")
		if !errors.Is(err, ErrAddressBlocked) {
			t.Fatalf("blocked redirect preflight error = %v, want ErrAddressBlocked", err)
		}
		if strings.Contains(err.Error(), fake.token) || strings.Contains(err.Error(), "169.254") || strings.Contains(err.Error(), "hidden-location") {
			t.Fatalf("blocked redirect error leaked token or location: %v", err)
		}
	})

	t.Run("open direct stream maps blocked target", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directLocation = "http://169.254.169.254/latest/meta-data/"
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

		if _, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodGet, "", ""); !errors.Is(err, ErrAddressNotAllowed) {
			t.Fatalf("blocked redirect direct stream error = %v, want ErrAddressNotAllowed", err)
		}
	})

	t.Run("loopback target refused and never contacted after escape hatch is off", func(t *testing.T) {
		fake := newPlaybackFake(t)
		target := newDirectRedirectTarget(t, nil)
		fake.directLocation = target.server.URL + "/private-target"
		fake.directBeforeRedirect = func() {
			_ = os.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "")
		}
		service, store, _, connectionID := seedPlaybackService(t, fake, Options{})
		connection, found := store.Get("acct", connectionID)
		if !found {
			t.Fatal("missing connection")
		}

		err := service.preflightDirectStream(context.Background(), connection, "movie-1", "", "")
		_ = os.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
		if !errors.Is(err, ErrAddressBlocked) {
			t.Fatalf("loopback redirect error = %v, want ErrAddressBlocked", err)
		}
		if len(target.snapshot()) != 0 {
			t.Fatalf("loopback redirect target was contacted %d times", len(target.snapshot()))
		}
		if strings.Contains(err.Error(), fake.token) || strings.Contains(err.Error(), target.server.URL) {
			t.Fatalf("loopback redirect error leaked token or URL: %v", err)
		}
	})
}

func TestJellyfinUpstreamRequestsUseMochilUserAgent(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("auth", func(t *testing.T) {
		var seen string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = r.Header.Get("User-Agent")
			_, _ = io.WriteString(w, `{"AccessToken":"issued-token","User":{"Id":"user-1","Name":"Alice"}}`)
		}))
		t.Cleanup(server.Close)
		if _, err := NewClient().AuthenticateByName(context.Background(), server.URL, "alice", "pw", "device"); err != nil {
			t.Fatalf("AuthenticateByName: %v", err)
		}
		assertMochilUserAgent(t, "auth request", seen)
	})

	t.Run("artwork", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		fake.artworkBody = []byte("image")
		if _, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); err != nil {
			t.Fatalf("Artwork: %v", err)
		}
		if len(fake.artworkRequests) != 1 {
			t.Fatalf("artwork requests = %d, want 1", len(fake.artworkRequests))
		}
		assertMochilUserAgent(t, "artwork request", fake.artworkRequests[0].Header.Get("User-Agent"))
	})
}
