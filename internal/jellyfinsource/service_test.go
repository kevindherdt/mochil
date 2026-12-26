package jellyfinsource

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeJellyfin struct {
	mu               sync.Mutex
	server           *httptest.Server
	username         string
	password         string
	userID           string
	userName         string
	authStatus       int
	authToken        string
	meStatus         int
	validToken       string
	authHits         int
	meHits           int
	logoutCount      int
	lastDeviceID     string
	lastAuthHeader   string
	lastLogoutHeader string
}

func newFakeJellyfin(t *testing.T) *fakeJellyfin {
	t.Helper()
	fake := &fakeJellyfin{
		username:   "alice",
		password:   "jellyfin-password",
		userID:     "jf-user-1",
		userName:   "Alice",
		authToken:  "token-one",
		validToken: "token-one",
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName":
			fake.authHits++
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			fake.lastDeviceID = headerValue(fake.lastAuthHeader, "DeviceId")
			if fake.authStatus != 0 {
				w.WriteHeader(fake.authStatus)
				return
			}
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
				"AccessToken": fake.authToken,
				"User":        map[string]string{"Id": fake.userID, "Name": fake.userName},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/Me":
			fake.meHits++
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			if fake.meStatus != 0 {
				w.WriteHeader(fake.meStatus)
				return
			}
			if headerValue(fake.lastAuthHeader, "Token") != fake.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": fake.userID, "Name": fake.userName})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Items":
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			if headerValue(fake.lastAuthHeader, "Token") != fake.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Views":
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			if headerValue(fake.lastAuthHeader, "Token") != fake.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}})
		case r.Method == http.MethodPost && r.URL.Path == "/Sessions/Logout":
			fake.logoutCount++
			fake.lastLogoutHeader = r.Header.Get("X-Emby-Authorization")
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func headerValue(header, key string) string {
	prefix := key + `="`
	index := strings.Index(header, prefix)
	if index < 0 {
		return ""
	}
	rest := header[index+len(prefix):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func (f *fakeJellyfin) setAuthToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.authToken = token
	f.validToken = token
}

func (f *fakeJellyfin) setMeStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meStatus = status
}

func TestServiceAddReauthKeepsIDDeviceAndName(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newFakeJellyfin(t)
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL+"/", "alice", "jellyfin-password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	normalized, _ := NormalizeURL(fake.server.URL)
	wantID := ConnectionID("acct", normalized, "jf-user-1")
	if summary.ID != wantID || summary.Name != "127.0.0.1" || summary.JellyfinUserName != "Alice" || summary.Status != StatusConnected {
		t.Fatalf("summary = %#v, want id %s", summary, wantID)
	}
	record, found := store.Get("acct", summary.ID)
	if !found || len(record.DeviceID) != 32 {
		t.Fatalf("record = %#v, found=%v", record, found)
	}
	if _, err := hex.DecodeString(record.DeviceID); err != nil {
		t.Fatalf("device id is not hex: %q", record.DeviceID)
	}
	originalDevice := record.DeviceID
	originalCreated := record.CreatedAt
	if _, err := service.Rename("acct", summary.ID, "Living room"); err != nil {
		t.Fatal(err)
	}
	fake.setAuthToken("token-two")
	second, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatalf("re-auth: %v", err)
	}
	if second.ID != summary.ID || second.Name != "Living room" || second.Status != StatusConnected {
		t.Fatalf("re-auth summary = %#v", second)
	}
	record, _ = store.Get("acct", summary.ID)
	if record.AccessToken != "token-two" || record.DeviceID != originalDevice || !record.CreatedAt.Equal(originalCreated) {
		t.Fatalf("re-auth did not update in place: %#v", record)
	}
	fake.mu.Lock()
	seenDevice := fake.lastDeviceID
	fake.mu.Unlock()
	if seenDevice != originalDevice {
		t.Fatalf("re-auth sent DeviceId %q, want reused %q", seenDevice, originalDevice)
	}
	if len(service.List("acct")) != 1 {
		t.Fatalf("re-auth created a duplicate: %#v", service.List("acct"))
	}
	encoded, _ := json.Marshal(service.List("acct"))
	for _, secret := range []string{"token-two", originalDevice, "jf-user-1", "jellyfin-password"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("summary JSON leaked %q: %s", secret, encoded)
		}
	}
}

func TestServicePasswordErrorsAndUnreachable(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newFakeJellyfin(t)
	service := NewService(mustOpenStore(t))
	if _, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "wrong"); !errors.Is(err, ErrRejected) {
		t.Fatalf("wrong password error = %v, want ErrRejected", err)
	}
	if len(service.List("acct")) != 0 {
		t.Fatal("failed sign-in stored a connection")
	}
	if _, err := service.AddPassword(context.Background(), "acct", "ftp://example.com", "alice", "pw"); !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("invalid url error = %v", err)
	}
	if _, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "  ", "pw"); !errors.Is(err, ErrMissingCredentials) {
		t.Fatalf("missing username error = %v", err)
	}
	fake.mu.Lock()
	fake.authStatus = http.StatusInternalServerError
	fake.mu.Unlock()
	if _, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password"); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("upstream 500 error = %v, want ErrBadResponse", err)
	}
	fake.mu.Lock()
	fake.authStatus = 0
	fake.mu.Unlock()
	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	if _, err := service.AddPassword(context.Background(), "acct", closedURL, "alice", "jellyfin-password"); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("unreachable error = %v, want ErrUnreachable", err)
	}
}

func TestServiceRefreshTransitionsAndPersistsNeedsReauth(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newFakeJellyfin(t)
	path := filepath.Join(t.TempDir(), "jellyfin-connections.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := service.Refresh(context.Background(), "acct", summary.ID)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if refreshed.Status != StatusConnected {
		t.Fatalf("refresh status = %q", refreshed.Status)
	}
	fake.mu.Lock()
	seenHeader := fake.lastAuthHeader
	fake.mu.Unlock()
	if headerValue(seenHeader, "Token") != "token-one" || headerValue(seenHeader, "DeviceId") == "" {
		t.Fatalf("refresh auth header = %q", seenHeader)
	}
	fake.setMeStatus(http.StatusUnauthorized)
	if _, err := service.Refresh(context.Background(), "acct", summary.ID); !errors.Is(err, ErrReauth) {
		t.Fatalf("refresh 401 error = %v, want ErrReauth", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := reopened.Get("acct", summary.ID)
	if !record.NeedsReauth {
		t.Fatal("needs_reauth was not persisted")
	}
	if list := service.List("acct"); list[0].Status != StatusReauth {
		t.Fatalf("status after 401 = %q, want reauth", list[0].Status)
	}
	fake.setMeStatus(0)
	if refreshed, err = service.Refresh(context.Background(), "acct", summary.ID); err != nil || refreshed.Status != StatusConnected {
		t.Fatalf("recovery refresh = %#v, %v", refreshed, err)
	}
	fake.setMeStatus(http.StatusInternalServerError)
	if _, err := service.Refresh(context.Background(), "acct", summary.ID); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("refresh 500 error = %v, want ErrBadResponse", err)
	}
	if list := service.List("acct"); list[0].Status != StatusUnreachable {
		t.Fatalf("status after 500 = %q, want unreachable", list[0].Status)
	}
	fake.setMeStatus(0)
	if refreshed, err = service.Refresh(context.Background(), "acct", summary.ID); err != nil || refreshed.Status != StatusConnected {
		t.Fatalf("post-unreachable refresh = %#v, %v", refreshed, err)
	}
	if _, err := service.Refresh(context.Background(), "acct", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing refresh error = %v", err)
	}
}

func TestServiceRemoveAndDeleteAccountLogoutBestEffort(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newFakeJellyfin(t)
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	fake.setAuthToken("token-acct")
	first, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Remove(context.Background(), "acct", first.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	fake.mu.Lock()
	logoutsAfterRemove := fake.logoutCount
	lastLogout := fake.lastLogoutHeader
	fake.mu.Unlock()
	if logoutsAfterRemove != 1 || headerValue(lastLogout, "Token") != "token-acct" {
		t.Fatalf("logout after remove count=%d header=%q", logoutsAfterRemove, lastLogout)
	}
	if err := service.Remove(context.Background(), "acct", first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second remove error = %v", err)
	}

	fake.setAuthToken("token-acct-2")
	acctConnection, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatal(err)
	}
	fake.setAuthToken("token-other")
	otherConnection, err := service.AddPassword(context.Background(), "other", fake.server.URL, "alice", "jellyfin-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteAccount("acct"); err != nil {
		t.Fatalf("delete account: %v", err)
	}
	if len(service.List("acct")) != 0 {
		t.Fatal("acct connections remained")
	}
	remaining := service.List("other")
	if len(remaining) != 1 || remaining[0].ID != otherConnection.ID || remaining[0].ID == acctConnection.ID {
		t.Fatalf("other account connections = %#v", remaining)
	}
	fake.mu.Lock()
	finalLogouts := fake.logoutCount
	fake.mu.Unlock()
	if finalLogouts != 2 {
		t.Fatalf("logout count = %d, want 2", finalLogouts)
	}
}

func TestServiceLoopbackRejectedUnlessAllowed(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "")
	fake := newFakeJellyfin(t)
	service := NewService(mustOpenStore(t))
	if _, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "jellyfin-password"); !errors.Is(err, ErrAddressNotAllowed) {
		t.Fatalf("loopback add error = %v, want ErrAddressNotAllowed", err)
	}
	fake.mu.Lock()
	hits := fake.authHits
	fake.mu.Unlock()
	if hits != 0 {
		t.Fatalf("blocked loopback request reached Jellyfin %d times", hits)
	}
}

func mustOpenStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestServiceRejectsInvalidStoredConnectionOnRefresh(t *testing.T) {
	service := &Service{store: mustOpenStore(t), client: NewClient(), now: func() time.Time { return time.Unix(1, 0) }}
	if _, err := service.Refresh(context.Background(), "acct", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v", err)
	}
}
