package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type quickConnectFake struct {
	mu            sync.Mutex
	server        *httptest.Server
	username      string
	password      string
	passwordToken string
	code          string
	secret        string
	token         string
	userID        string
	userName      string

	initiateStatus  int
	pollStatus      int
	authorizeStatus int
	authenticated   bool
	flakyPolls      int

	views       []any
	viewsStatus int
	viewsHits   int
	viewsHeader string

	// authorizeStarted/authorizeRelease pause one authorize response so a
	// test can cancel or remove the connection while the poller has an
	// authorization request in flight.
	authorizeStarted chan struct{}
	authorizeRelease chan struct{}

	initiateHits  int
	pollHits      int
	authorizeHits int
	logoutHits    int

	lastInitiateHeader   string
	lastPollHeader       string
	lastAuthorizeHeader  string
	lastInitiateDeviceID string
	lastPollDeviceID     string
	lastAuthorizeDevice  string
	lastLogoutHeader     string
}

func newQuickConnectFake(t *testing.T) *quickConnectFake {
	t.Helper()
	fake := &quickConnectFake{
		username:      "alice",
		password:      "jellyfin-password",
		passwordToken: "password-token",
		code:          "627384",
		secret:        "quick-connect-secret-xyz",
		token:         "quick-token-1",
		userID:        "jf-user-1",
		userName:      "Alice",
		views: []any{
			map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
			map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
			map[string]any{"Id": "view-music", "Name": "Music", "CollectionType": "music"},
		},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/QuickConnect/Initiate":
			fake.initiateHits++
			fake.lastInitiateHeader = r.Header.Get("X-Emby-Authorization")
			fake.lastInitiateDeviceID = headerValue(fake.lastInitiateHeader, "DeviceId")
			if fake.initiateStatus != 0 {
				w.WriteHeader(fake.initiateStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Code": fake.code, "Secret": fake.secret})
		case r.Method == http.MethodGet && r.URL.Path == "/QuickConnect/Connect":
			fake.pollHits++
			fake.lastPollHeader = r.Header.Get("X-Emby-Authorization")
			fake.lastPollDeviceID = headerValue(fake.lastPollHeader, "DeviceId")
			if fake.pollStatus != 0 {
				w.WriteHeader(fake.pollStatus)
				return
			}
			if r.URL.Query().Get("secret") != fake.secret {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if fake.flakyPolls > 0 {
				fake.flakyPolls--
				if hijacker, ok := w.(http.Hijacker); ok {
					if conn, _, err := hijacker.Hijack(); err == nil {
						// Send headers promising more body than follows: reading
						// fails with an upstream error without triggering
						// net/http's transparent retry of a bare EOF.
						_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\""))
						_ = conn.Close()
						return
					}
				}
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"Authenticated": fake.authenticated})
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateWithQuickConnect":
			fake.authorizeHits++
			fake.lastAuthorizeHeader = r.Header.Get("X-Emby-Authorization")
			fake.lastAuthorizeDevice = headerValue(fake.lastAuthorizeHeader, "DeviceId")
			if fake.authorizeStatus != 0 {
				w.WriteHeader(fake.authorizeStatus)
				return
			}
			var body struct {
				Secret string `json:"Secret"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body.Secret != fake.secret {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if fake.authorizeStarted != nil && fake.authorizeRelease != nil {
				started := fake.authorizeStarted
				release := fake.authorizeRelease
				fake.authorizeStarted = nil
				fake.authorizeRelease = nil
				close(started)
				// Release the fake's mutex while blocked so concurrent
				// logout or poll requests are not serialized behind the gate.
				fake.mu.Unlock()
				<-release
				fake.mu.Lock()
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": fake.token,
				"User":        map[string]string{"Id": fake.userID, "Name": fake.userName},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Views":
			fake.viewsHits++
			fake.viewsHeader = r.Header.Get("X-Emby-Authorization")
			if fake.viewsStatus != 0 {
				w.WriteHeader(fake.viewsStatus)
				return
			}
			token := headerValue(fake.viewsHeader, "Token")
			if token != fake.token && token != fake.passwordToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": fake.views})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Items":
			if fake.viewsStatus != 0 {
				w.WriteHeader(fake.viewsStatus)
				return
			}
			token := headerValue(r.Header.Get("X-Emby-Authorization"), "Token")
			if token != fake.token && token != fake.passwordToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName":
			var body struct {
				Username string `json:"Username"`
				Pw       string `json:"Pw"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body.Username != fake.username || body.Pw != fake.password {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": fake.passwordToken,
				"User":        map[string]string{"Id": fake.userID, "Name": fake.userName},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/Sessions/Logout":
			fake.logoutHits++
			fake.lastLogoutHeader = r.Header.Get("X-Emby-Authorization")
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *quickConnectFake) setAuthenticated(value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.authenticated = value
}

func (f *quickConnectFake) setToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.token = token
}

func (f *quickConnectFake) setInitiateStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.initiateStatus = status
}

func (f *quickConnectFake) setPollStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pollStatus = status
}

func (f *quickConnectFake) setAuthorizeStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.authorizeStatus = status
}

func (f *quickConnectFake) setViewsStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.viewsStatus = status
}

func (f *quickConnectFake) setFlakyPolls(count int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flakyPolls = count
}

// blockAuthorize gates the next successful AuthenticateWithQuickConnect
// response until release is called. started closes once the request reached
// the endpoint and is waiting to respond.
func (f *quickConnectFake) blockAuthorize() (started <-chan struct{}, release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	startedCh := make(chan struct{})
	releaseCh := make(chan struct{})
	f.authorizeStarted = startedCh
	f.authorizeRelease = releaseCh
	var once sync.Once
	return startedCh, func() { once.Do(func() { close(releaseCh) }) }
}

func (f *quickConnectFake) counts() (initiateHits, pollHits, authorizeHits, logoutHits int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.initiateHits, f.pollHits, f.authorizeHits, f.logoutHits
}

func (f *quickConnectFake) pollCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pollHits
}

func (f *quickConnectFake) headers() (initiateHeader, pollHeader, authorizeHeader string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastInitiateHeader, f.lastPollHeader, f.lastAuthorizeHeader
}

func (f *quickConnectFake) initiateDevice() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastInitiateDeviceID
}

func newQuickConnectService(t *testing.T, options Options) (*Service, *Store) {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewServiceWithOptions(store, options)
	t.Cleanup(service.Close)
	return service, store
}

func waitForQuickState(t *testing.T, service *Service, account, pendingID string, want QuickConnectState, timeout time.Duration) QuickConnect {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		status := service.QuickConnectStatus(account, pendingID)
		if status.Status == want {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("Quick Connect %s did not reach %q in %s; last = %#v", pendingID, want, timeout, status)
		}
		time.Sleep(3 * time.Millisecond)
	}
}

func waitForCondition(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(3 * time.Millisecond)
	}
}

func TestQuickConnectHappyPathAuthorizesAndReauthKeepsStableID(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})
	normalized, err := NormalizeURL(fake.server.URL)
	if err != nil {
		t.Fatal(err)
	}

	session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL+"/", "")
	if err != nil {
		t.Fatalf("InitiateQuickConnect: %v", err)
	}
	if session.Status != QuickConnectStatePending || session.PendingID == "" || session.Code != "627 384" {
		t.Fatalf("initiate response = %#v", session)
	}
	if session.ExpiresAt.Before(time.Now().Add(time.Second)) {
		t.Fatalf("expires_at too soon: %v", session.ExpiresAt)
	}
	encoded, _ := json.Marshal(session)
	for _, forbidden := range []string{fake.secret, fake.token, "Secret", "secret"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("initiate response leaked %q: %s", forbidden, encoded)
		}
	}
	if status := service.QuickConnectStatus("acct", session.PendingID); status.Status != QuickConnectStatePending || status.Code != "627 384" {
		t.Fatalf("pending status = %#v", status)
	}
	if other := service.QuickConnectStatus("other", session.PendingID); other.Status != QuickConnectStateExpired {
		t.Fatalf("another account saw pending state: %#v", other)
	}
	if len(service.List("acct")) != 0 {
		t.Fatal("initiate alone stored a connection")
	}

	fake.setAuthenticated(true)
	authorized := waitForQuickState(t, service, "acct", session.PendingID, QuickConnectStateAuthorized, time.Second)
	wantID := ConnectionID("acct", normalized, "jf-user-1")
	if authorized.ConnectionID != wantID || authorized.Error != "" {
		t.Fatalf("authorized status = %#v, want connection id %s", authorized, wantID)
	}
	encoded, _ = json.Marshal(authorized)
	for _, forbidden := range []string{fake.secret, fake.token, "quick-token"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("authorized status leaked %q: %s", forbidden, encoded)
		}
	}
	record, found := store.Get("acct", wantID)
	if !found || record.AccessToken != fake.token || record.NeedsReauth || len(record.DeviceID) != 32 || record.JellyfinUserName != "Alice" {
		t.Fatalf("stored connection = %#v, found=%v", record, found)
	}
	if len(record.Views) != 3 || record.ViewsUpdatedAt.IsZero() {
		t.Fatalf("Quick Connect did not cache views: %#v", record)
	}
	libraries := service.Libraries("acct")
	if len(libraries) != 2 ||
		libraries[0].ID != LibraryID(wantID, "view-movies") || libraries[0].Kind != "movies" || libraries[0].Count != 3 ||
		libraries[1].ID != LibraryID(wantID, "view-tv") || libraries[1].Kind != "tv" || libraries[1].Count != 2 {
		t.Fatalf("libraries after Quick Connect = %#v", libraries)
	}
	initiateHeader, pollHeader, authorizeHeader := fake.headers()
	if headerValue(initiateHeader, "Token") != "" || headerValue(pollHeader, "Token") != "" || headerValue(authorizeHeader, "Token") != "" {
		t.Fatalf("Quick Connect sent a token before sign-in: %q %q %q", initiateHeader, pollHeader, authorizeHeader)
	}
	if headerValue(initiateHeader, "DeviceId") != record.DeviceID || headerValue(pollHeader, "DeviceId") != record.DeviceID || headerValue(authorizeHeader, "DeviceId") != record.DeviceID {
		t.Fatalf("DeviceId was not stable across Quick Connect: %q %q %q, want %s", initiateHeader, pollHeader, authorizeHeader, record.DeviceID)
	}

	// The poller stops once authorized.
	hits := fake.pollCount()
	time.Sleep(40 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("poller kept running after authorization: %d -> %d", hits, fake.pollCount())
	}

	// Re-auth through Quick Connect with connection_id: same connection id,
	// same device id, same list length, needs_reauth cleared, new token stored.
	if _, err := store.Rename("acct", wantID, "Living room"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetNeedsReauth("acct", wantID, true); err != nil {
		t.Fatal(err)
	}
	originalDeviceID := record.DeviceID
	fake.setAuthenticated(false)
	fake.setToken("quick-token-2")
	reauth, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, wantID)
	if err != nil {
		t.Fatalf("re-auth initiate: %v", err)
	}
	if got := fake.initiateDevice(); got != originalDeviceID {
		t.Fatalf("re-auth initiate DeviceId = %q, want reused %q", got, originalDeviceID)
	}
	if status := service.QuickConnectStatus("acct", reauth.PendingID); status.Status != QuickConnectStatePending {
		t.Fatalf("re-auth pending status = %#v", status)
	}
	fake.setAuthenticated(true)
	authorized = waitForQuickState(t, service, "acct", reauth.PendingID, QuickConnectStateAuthorized, time.Second)
	if authorized.ConnectionID != wantID {
		t.Fatalf("re-auth connection id = %q, want %q", authorized.ConnectionID, wantID)
	}
	items := service.List("acct")
	if len(items) != 1 || items[0].ID != wantID || items[0].Name != "Living room" || items[0].Status != StatusConnected {
		t.Fatalf("connections after re-auth = %#v", items)
	}
	record, _ = store.Get("acct", wantID)
	if record.AccessToken != "quick-token-2" || record.NeedsReauth {
		t.Fatalf("re-auth stored record = %#v", record)
	}
	// Stored device id must still be the original one.
	if got := fake.initiateDevice(); got != originalDeviceID || record.DeviceID != originalDeviceID {
		t.Fatalf("stored device id changed across re-auth: fake=%q record=%q original=%q", got, record.DeviceID, originalDeviceID)
	}
}

func TestQuickConnectViewsFailureStillAuthorizes(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	fake.setViewsStatus(http.StatusInternalServerError)
	service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})

	session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	fake.setAuthenticated(true)
	authorized := waitForQuickState(t, service, "acct", session.PendingID, QuickConnectStateAuthorized, time.Second)
	record, found := store.Get("acct", authorized.ConnectionID)
	if !found || record.AccessToken != fake.token || record.NeedsReauth {
		t.Fatalf("connection after failed views fetch = %#v, found=%v", record, found)
	}
	if len(record.Views) != 0 || !record.ViewsUpdatedAt.IsZero() {
		t.Fatalf("failed views fetch stored unexpected views: %#v", record)
	}
	if items := service.List("acct"); len(items) != 1 || items[0].Status != StatusConnected {
		t.Fatalf("connection status after failed views fetch = %#v", items)
	}
}

func TestQuickConnectReauthMatchesPasswordIdentity(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})
	passwordSummary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	original, _ := store.Get("acct", passwordSummary.ID)
	if original.AccessToken != "password-token" {
		t.Fatalf("password record = %#v", original)
	}
	if err := store.SetNeedsReauth("acct", passwordSummary.ID, true); err != nil {
		t.Fatal(err)
	}
	reauth, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, passwordSummary.ID)
	if err != nil {
		t.Fatalf("re-auth quick connect: %v", err)
	}
	if got := fake.initiateDevice(); got != original.DeviceID {
		t.Fatalf("quick connect re-auth DeviceId = %q, want password connection's %q", got, original.DeviceID)
	}
	fake.setAuthenticated(true)
	authorized := waitForQuickState(t, service, "acct", reauth.PendingID, QuickConnectStateAuthorized, time.Second)
	if authorized.ConnectionID != passwordSummary.ID {
		t.Fatalf("quick connect re-auth id = %q, want password connection id %q", authorized.ConnectionID, passwordSummary.ID)
	}
	record, _ := store.Get("acct", passwordSummary.ID)
	if record.AccessToken != fake.token || record.DeviceID != original.DeviceID || record.NeedsReauth {
		t.Fatalf("record after quick connect re-auth = %#v, original device %q", record, original.DeviceID)
	}
	if len(service.List("acct")) != 1 {
		t.Fatalf("re-auth duplicated connection: %#v", service.List("acct"))
	}
}

func TestQuickConnectDisabledOnInitiateAndPoll(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: time.Second, MaxUnreachablePolls: 3})

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		fake.setInitiateStatus(status)
		if _, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, ""); !errors.Is(err, ErrQuickConnectDisabled) {
			t.Fatalf("initiate status %d error = %v, want ErrQuickConnectDisabled", status, err)
		}
	}
	if _, pollHits, _, _ := fake.counts(); pollHits != 0 {
		t.Fatalf("disabled initiate still started polling: %d", pollHits)
	}
	if items := service.List("acct"); len(items) != 0 {
		t.Fatalf("disabled initiate stored connections: %#v", items)
	}

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		fake.setInitiateStatus(0)
		fake.setPollStatus(status)
		session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
		if err != nil {
			t.Fatalf("initiate before poll %d: %v", status, err)
		}
		failed := waitForQuickState(t, service, "acct", session.PendingID, QuickConnectStateFailed, time.Second)
		if !strings.Contains(failed.Error, "Quick Connect is disabled") || !strings.Contains(failed.Error, "password") || failed.ConnectionID != "" {
			t.Fatalf("poll %d failed status = %#v", status, failed)
		}
		if strings.Contains(failed.Error, fake.secret) {
			t.Fatalf("failed status leaked secret: %#v", failed)
		}
		hits := fake.pollCount()
		time.Sleep(30 * time.Millisecond)
		if fake.pollCount() != hits {
			t.Fatalf("poller continued after disabled poll %d: %d -> %d", status, hits, fake.pollCount())
		}
		service.CancelQuickConnect("acct", session.PendingID)
	}
	if items := service.List("acct"); len(items) != 0 {
		t.Fatalf("disabled poll stored connections: %#v", items)
	}
	// No secret ever reached the store file.
	if _, raw := readStoredConnectionFile(t, store.path); strings.Contains(string(raw), fake.secret) {
		t.Fatal("Quick Connect secret was written to the connection store")
	}
}

func TestQuickConnectAuthorizeRejectedFailsCleanly(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	fake.setAuthorizeStatus(http.StatusForbidden)
	service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: time.Second, MaxUnreachablePolls: 3})
	session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	fake.setAuthenticated(true)
	failed := waitForQuickState(t, service, "acct", session.PendingID, QuickConnectStateFailed, time.Second)
	if failed.Error != ErrQuickConnectRejected.Error() || failed.ConnectionID != "" {
		t.Fatalf("rejected authorize status = %#v", failed)
	}
	if items := service.List("acct"); len(items) != 0 {
		t.Fatalf("rejected authorize stored connection: %#v", items)
	}
	if _, raw := readStoredConnectionFile(t, store.path); strings.Contains(string(raw), fake.secret) {
		t.Fatal("secret reached the store after rejected authorize")
	}
}

func TestQuickConnectCancelAndExpiryStopPoller(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 250 * time.Millisecond, MaxUnreachablePolls: 3})

	session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, time.Second, "initial Quick Connect polls", func() bool { return fake.pollCount() >= 2 })

	// Another account cannot cancel or observe the attempt.
	service.CancelQuickConnect("other", session.PendingID)
	if status := service.QuickConnectStatus("acct", session.PendingID); status.Status != QuickConnectStatePending {
		t.Fatalf("cross-account cancel changed status: %#v", status)
	}

	service.CancelQuickConnect("acct", session.PendingID)
	if status := service.QuickConnectStatus("acct", session.PendingID); status.Status != QuickConnectStateExpired {
		t.Fatalf("cancelled status = %#v, want expired", status)
	}
	time.Sleep(20 * time.Millisecond)
	hits := fake.pollCount()
	time.Sleep(40 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("poller kept running after cancel: %d -> %d", hits, fake.pollCount())
	}

	expiring, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, time.Second, "polls before expiry", func() bool { return fake.pollCount() > hits })
	expired := waitForQuickState(t, service, "acct", expiring.PendingID, QuickConnectStateExpired, time.Second)
	if expired.Status != QuickConnectStateExpired {
		t.Fatalf("expired status = %#v", expired)
	}
	time.Sleep(20 * time.Millisecond)
	hits = fake.pollCount()
	time.Sleep(40 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("poller kept running after expiry: %d -> %d", hits, fake.pollCount())
	}
	if items := service.List("acct"); len(items) != 0 {
		t.Fatalf("expired attempt stored connection: %#v", items)
	}
}

func TestQuickConnectPollerToleratesUnreachablePolls(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})

	fake.setFlakyPolls(3)
	session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, time.Second, "three unreachable polls and one good poll", func() bool { return fake.pollCount() >= 4 })
	if status := service.QuickConnectStatus("acct", session.PendingID); status.Status != QuickConnectStatePending {
		t.Fatalf("status after tolerated unreachable polls = %#v, want pending", status)
	}
	fake.setAuthenticated(true)
	authorized := waitForQuickState(t, service, "acct", session.PendingID, QuickConnectStateAuthorized, time.Second)
	if authorized.ConnectionID == "" {
		t.Fatalf("authorized without connection id: %#v", authorized)
	}
	hits := fake.pollCount()
	time.Sleep(30 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("poller kept running after recovery: %d -> %d", hits, fake.pollCount())
	}

	// One more unreachable poll than the tolerance fails the attempt.
	fake.setAuthenticated(false)
	fake.setFlakyPolls(4)
	second, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	failed := waitForQuickState(t, service, "acct", second.PendingID, QuickConnectStateFailed, time.Second)
	if failed.Error != ErrUnreachable.Error() {
		t.Fatalf("over-tolerance failed status = %#v", failed)
	}
	if _, pollHits, _, _ := fake.counts(); pollHits < hits+4 {
		t.Fatalf("over-tolerance poll hits = %d, want at least %d", pollHits, hits+4)
	}
	hits = fake.pollCount()
	time.Sleep(30 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("poller kept running after over-tolerance failure: %d -> %d", hits, fake.pollCount())
	}
}

func TestQuickConnectPendingLimitPerAccount(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: time.Hour, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})

	sessions := make([]QuickConnect, 0, MaximumPendingQuickConnectPerAccount)
	for index := 0; index < MaximumPendingQuickConnectPerAccount; index++ {
		session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
		if err != nil {
			t.Fatalf("attempt %d: %v", index, err)
		}
		sessions = append(sessions, session)
	}
	if _, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, ""); !errors.Is(err, ErrQuickConnectLimit) {
		t.Fatalf("ninth attempt error = %v, want ErrQuickConnectLimit", err)
	}
	if initiateHits, _, _, _ := fake.counts(); initiateHits != MaximumPendingQuickConnectPerAccount {
		t.Fatalf("ninth attempt reached Jellyfin: %d initiate hits", initiateHits)
	}
	if _, err := service.InitiateQuickConnect(context.Background(), "other", fake.server.URL, ""); err != nil {
		t.Fatalf("another account was blocked by the limit: %v", err)
	}
	service.CancelQuickConnect("acct", sessions[0].PendingID)
	if _, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, ""); err != nil {
		t.Fatalf("attempt after cancel: %v", err)
	}
}

func TestQuickConnectDeleteAccountAndRemoveCancelPending(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})

	connection, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatal(err)
	}
	pending, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, connection.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, time.Second, "pending polls", func() bool { return fake.pollCount() >= 2 })

	if err := service.DeleteAccount("acct"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
		t.Fatalf("deleted account pending status = %#v, want expired", status)
	}
	if items := service.List("acct"); len(items) != 0 {
		t.Fatalf("deleted account connections = %#v", items)
	}
	if _, found := store.Get("acct", connection.ID); found {
		t.Fatal("deleted account connection remained in the store")
	}
	if _, _, _, logoutHits := fake.counts(); logoutHits != 1 {
		t.Fatalf("logout hits after account delete = %d, want 1", logoutHits)
	}
	time.Sleep(20 * time.Millisecond)
	hits := fake.pollCount()
	time.Sleep(40 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("deleted account's poller kept running: %d -> %d", hits, fake.pollCount())
	}
	// Another account's pending attempt is not touched by that deletion.
	otherPending, err := service.InitiateQuickConnect(context.Background(), "other", fake.server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if status := service.QuickConnectStatus("other", otherPending.PendingID); status.Status != QuickConnectStatePending {
		t.Fatalf("other account pending status = %#v, want pending", status)
	}
	service.CancelQuickConnect("other", otherPending.PendingID)
}

func TestQuickConnectRemoveConnectionCancelsPendingReauth(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})
	connection, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatal(err)
	}
	pending, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, connection.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, time.Second, "pending re-auth poll", func() bool { return fake.pollCount() >= 1 })
	if err := service.Remove(context.Background(), "acct", connection.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
		t.Fatalf("removed connection's pending re-auth status = %#v, want expired", status)
	}
	time.Sleep(20 * time.Millisecond)
	hits := fake.pollCount()
	time.Sleep(40 * time.Millisecond)
	if fake.pollCount() != hits {
		t.Fatalf("poller kept running after connection removal: %d -> %d", hits, fake.pollCount())
	}
}

// TestQuickConnectInHandAuthorizeResultDoesNotResurrectRemovedConnection pauses
// the poller after Jellyfin has already approved the secret, removes the
// connection or the whole account, then lets completion run. Holding the
// authorization result in hand must not recreate a removed row.
func TestQuickConnectInHandAuthorizeResultDoesNotResurrectRemovedConnection(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	cases := []struct {
		name   string
		cancel func(t *testing.T, service *Service, account, id string)
	}{
		{
			name: "remove connection",
			cancel: func(t *testing.T, service *Service, account, id string) {
				t.Helper()
				if err := service.Remove(context.Background(), account, id); err != nil {
					t.Fatalf("Remove: %v", err)
				}
			},
		},
		{
			name: "delete account",
			cancel: func(t *testing.T, service *Service, account, _ string) {
				t.Helper()
				if err := service.DeleteAccount(account); err != nil {
					t.Fatalf("DeleteAccount: %v", err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newQuickConnectFake(t)
			service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})
			connection, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
			if err != nil {
				t.Fatal(err)
			}
			authReturned := make(chan struct{})
			releaseAuth := make(chan struct{})
			settled := make(chan struct{})
			service.quickConnectHooks = &quickConnectTestHooks{
				afterAuthenticate: func() {
					close(authReturned)
					<-releaseAuth
				},
				afterPoller: func() { close(settled) },
			}
			fake.setAuthenticated(true)
			pending, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, connection.ID)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-authReturned:
			case <-time.After(time.Second):
				t.Fatal("poller never received the Quick Connect authorization result")
			}
			// Jellyfin approved the secret and the poller holds the result;
			// cancellation lands before completion can persist it.
			tc.cancel(t, service, "acct", connection.ID)
			if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
				t.Fatalf("pending status after cancel = %#v, want expired", status)
			}
			close(releaseAuth)
			select {
			case <-settled:
			case <-time.After(time.Second):
				t.Fatal("Quick Connect poller did not exit after cancellation")
			}
			if _, found := store.Get("acct", connection.ID); found {
				t.Fatal("in-flight authorization resurrected a removed connection")
			}
			if items := service.List("acct"); len(items) != 0 {
				t.Fatalf("connections after cancellation = %#v, want none", items)
			}
			if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
				t.Fatalf("final pending status = %#v, want expired", status)
			}
		})
	}
}

// TestQuickConnectRemoveWhileAuthorizeInFlightClearsState blocks Jellyfin's
// AuthenticateWithQuickConnect endpoint until Remove/DeleteAccount has run,
// then releases the response. The poller must stop and nothing may be stored.
func TestQuickConnectRemoveWhileAuthorizeInFlightClearsState(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	cases := []struct {
		name   string
		cancel func(t *testing.T, service *Service, account, id string)
	}{
		{
			name: "remove connection",
			cancel: func(t *testing.T, service *Service, account, id string) {
				t.Helper()
				if err := service.Remove(context.Background(), account, id); err != nil {
					t.Fatalf("Remove: %v", err)
				}
			},
		},
		{
			name: "delete account",
			cancel: func(t *testing.T, service *Service, account, _ string) {
				t.Helper()
				if err := service.DeleteAccount(account); err != nil {
					t.Fatalf("DeleteAccount: %v", err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newQuickConnectFake(t)
			service, store := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})
			settled := make(chan struct{})
			service.quickConnectHooks = &quickConnectTestHooks{afterPoller: func() { close(settled) }}
			connection, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
			if err != nil {
				t.Fatal(err)
			}
			started, release := fake.blockAuthorize()
			defer release()
			fake.setAuthenticated(true)
			pending, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, connection.ID)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("authorize request never reached the fake Jellyfin server")
			}
			tc.cancel(t, service, "acct", connection.ID)
			if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
				t.Fatalf("pending status after cancel = %#v, want expired", status)
			}
			release()
			select {
			case <-settled:
			case <-time.After(time.Second):
				t.Fatal("Quick Connect poller did not exit after the blocked authorize was released")
			}
			if _, found := store.Get("acct", connection.ID); found {
				t.Fatal("blocked authorization stored a connection after cancellation")
			}
			if items := service.List("acct"); len(items) != 0 {
				t.Fatalf("connections after blocked authorize cancellation = %#v, want none", items)
			}
			if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
				t.Fatalf("final pending status = %#v, want expired", status)
			}
		})
	}
}

// TestQuickConnectFinishedAttemptsDoNotCountTowardLimit fills the TTL window
// with finished attempts, then verifies the 8-slot cap bounds only attempts
// that are still pending.
func TestQuickConnectFinishedAttemptsDoNotCountTowardLimit(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 5 * time.Second, MaxUnreachablePolls: 3})

	// Four authorized and four failed attempts stay terminal in the map for
	// the rest of the TTL.
	for index := 0; index < MaximumPendingQuickConnectPerAccount; index++ {
		var want QuickConnectState
		switch index % 2 {
		case 0:
			fake.setAuthorizeStatus(0)
			fake.setAuthenticated(true)
			want = QuickConnectStateAuthorized
		default:
			fake.setAuthorizeStatus(http.StatusForbidden)
			fake.setAuthenticated(true)
			want = QuickConnectStateFailed
		}
		session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
		if err != nil {
			t.Fatalf("finished attempt %d: %v", index, err)
		}
		waitForQuickState(t, service, "acct", session.PendingID, want, time.Second)
	}
	fake.setAuthorizeStatus(0)
	fake.setAuthenticated(false)
	// Keep new attempts pending while the cap is exercised.
	service.pollInterval = time.Hour

	initiateHitsBefore, _, _, _ := fake.counts()
	pending := make([]QuickConnect, 0, MaximumPendingQuickConnectPerAccount)
	for index := 0; index < MaximumPendingQuickConnectPerAccount; index++ {
		session, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
		if err != nil {
			t.Fatalf("pending attempt %d after finished attempts: %v", index, err)
		}
		pending = append(pending, session)
	}
	if _, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, ""); !errors.Is(err, ErrQuickConnectLimit) {
		t.Fatalf("ninth concurrent pending attempt error = %v, want ErrQuickConnectLimit", err)
	}
	if initiateHits, _, _, _ := fake.counts(); initiateHits != initiateHitsBefore+MaximumPendingQuickConnectPerAccount {
		t.Fatalf("limit-rejected attempt still reached Jellyfin: %d initiate hits, want %d", initiateHits, initiateHitsBefore+MaximumPendingQuickConnectPerAccount)
	}
	service.CancelQuickConnect("acct", pending[0].PendingID)
	if _, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, ""); err != nil {
		t.Fatalf("attempt after cancel: %v", err)
	}
}

func TestQuickConnectPendingMapRace(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: 2 * time.Millisecond, PendingTTL: 40 * time.Millisecond, MaxUnreachablePolls: 2})

	stop := make(chan struct{})
	var toggler sync.WaitGroup
	toggler.Add(1)
	go func() {
		defer toggler.Done()
		approved := false
		for {
			select {
			case <-stop:
				return
			default:
			}
			approved = !approved
			fake.setAuthenticated(approved)
			fake.setToken("race-token")
			time.Sleep(time.Millisecond)
		}
	}()

	accounts := []string{"acct-a", "acct-b", "acct-c", "acct-d"}
	errs := make(chan error, 64)
	var workers sync.WaitGroup
	for _, account := range accounts {
		account := account
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := 0; index < 12; index++ {
				session, err := service.InitiateQuickConnect(context.Background(), account, fake.server.URL, "")
				if err != nil {
					if errors.Is(err, ErrQuickConnectLimit) || errors.Is(err, ErrQuickConnectExpired) {
						continue
					}
					select {
					case errs <- err:
					default:
					}
					continue
				}
				_ = service.QuickConnectStatus(account, session.PendingID)
				_ = service.List(account)
				if index%3 == 0 {
					service.CancelQuickConnect(account, session.PendingID)
				}
				if index%5 == 0 {
					_ = service.DeleteAccount(account)
				}
			}
		}()
	}
	workers.Wait()
	close(stop)
	toggler.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Quick Connect error: %v", err)
	}
	service.Close()
	if list := service.List("acct-a"); len(list) != 0 {
		// DeleteAccount ran in the loop; a later successful attempt could have
		// authorized after the last delete. Only the store's own consistency
		// matters here, so assert reads do not panic or race.
		_ = list
	}
}

// Close must wait for every Quick Connect poller it cancels so no goroutine
// survives the old handler generation, and a closed service must not start a
// new poller afterwards.
func TestServiceCloseWaitsForQuickConnectPoller(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newQuickConnectFake(t)
	service, _ := newQuickConnectService(t, Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 3})
	authorizeStarted := make(chan struct{})
	releaseAuthorize := make(chan struct{})
	pollerExited := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseAuthorize) }) }
	defer release()
	service.quickConnectHooks = &quickConnectTestHooks{
		afterAuthenticate: func() {
			close(authorizeStarted)
			<-releaseAuthorize
		},
		afterPoller: func() { close(pollerExited) },
	}
	fake.setAuthenticated(true)
	pending, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, "")
	if err != nil {
		t.Fatalf("InitiateQuickConnect: %v", err)
	}
	select {
	case <-authorizeStarted:
	case <-time.After(time.Second):
		t.Fatal("Quick Connect poller never reached authorization")
	}

	closed := make(chan struct{})
	go func() {
		service.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while its Quick Connect poller was still running")
	case <-time.After(40 * time.Millisecond):
	}
	release()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after the poller was released")
	}
	select {
	case <-pollerExited:
	case <-time.After(time.Second):
		t.Fatal("Quick Connect poller did not exit")
	}
	if status := service.QuickConnectStatus("acct", pending.PendingID); status.Status != QuickConnectStateExpired {
		t.Fatalf("pending status after Close = %#v, want expired", status)
	}
	if _, err := service.InitiateQuickConnect(context.Background(), "acct", fake.server.URL, ""); err == nil {
		t.Fatal("closed service started a new Quick Connect attempt")
	}
}

func readStoredConnectionFile(t *testing.T, path string) (os.FileInfo, []byte) {
	t.Helper()
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return info, raw
}
