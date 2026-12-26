package web

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
)

type webFakeJellyfin struct {
	mu                    sync.Mutex
	server                *httptest.Server
	username              string
	password              string
	userID                string
	userName              string
	authToken             string
	validToken            string
	views                 []any
	authStatus            int
	meStatus              int
	authHits              int
	meHits                int
	logoutCount           int
	lastAuthDeviceID      string
	lastAuthHeader        string
	lastLogoutHeader      string
	qcCode                string
	qcSecret              string
	qcToken               string
	qcUserID              string
	qcUserName            string
	qcInitiateStatus      int
	qcPollStatus          int
	qcAuthorizeStatus     int
	qcAuthenticated       bool
	qcInitiateHits        int
	qcPollHits            int
	qcAuthorizeHits       int
	lastQCInitiateHeader  string
	lastQCInitiateDevice  string
	lastQCPollHeader      string
	lastQCAuthorizeHeader string
}

func newWebFakeJellyfin(t *testing.T) *webFakeJellyfin {
	t.Helper()
	fake := &webFakeJellyfin{
		username:   "alice",
		password:   "jellyfin-password",
		userID:     "jf-user-1",
		userName:   "Alice",
		authToken:  "token-one",
		validToken: "token-one",
		qcCode:     "627384",
		qcSecret:   "quick-connect-secret-xyz",
		qcToken:    "qc-token-1",
		qcUserID:   "jf-user-1",
		qcUserName: "Alice",
		views: []any{
			map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
			map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
		},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/QuickConnect/Initiate":
			fake.qcInitiateHits++
			fake.lastQCInitiateHeader = r.Header.Get("X-Emby-Authorization")
			fake.lastQCInitiateDevice = webHeaderValue(fake.lastQCInitiateHeader, "DeviceId")
			if fake.qcInitiateStatus != 0 {
				w.WriteHeader(fake.qcInitiateStatus)
				_, _ = io.WriteString(w, "upstream-secret-body")
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Code": fake.qcCode, "Secret": fake.qcSecret})
		case r.Method == http.MethodGet && r.URL.Path == "/QuickConnect/Connect":
			fake.qcPollHits++
			fake.lastQCPollHeader = r.Header.Get("X-Emby-Authorization")
			if fake.qcPollStatus != 0 {
				w.WriteHeader(fake.qcPollStatus)
				_, _ = io.WriteString(w, "upstream-secret-body")
				return
			}
			if r.URL.Query().Get("secret") != fake.qcSecret {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"Authenticated": fake.qcAuthenticated})
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateWithQuickConnect":
			fake.qcAuthorizeHits++
			fake.lastQCAuthorizeHeader = r.Header.Get("X-Emby-Authorization")
			if fake.qcAuthorizeStatus != 0 {
				w.WriteHeader(fake.qcAuthorizeStatus)
				_, _ = io.WriteString(w, "upstream-secret-body")
				return
			}
			var body struct {
				Secret string `json:"Secret"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body.Secret != fake.qcSecret {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fake.validToken = fake.qcToken
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": fake.qcToken,
				"User":        map[string]string{"Id": fake.qcUserID, "Name": fake.qcUserName},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName":
			fake.authHits++
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			fake.lastAuthDeviceID = webHeaderValue(fake.lastAuthHeader, "DeviceId")
			if fake.authStatus != 0 {
				w.WriteHeader(fake.authStatus)
				_, _ = io.WriteString(w, "upstream-secret-body")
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
				_, _ = io.WriteString(w, "upstream-secret-body")
				return
			}
			if webHeaderValue(fake.lastAuthHeader, "Token") != fake.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": fake.userID, "Name": fake.userName})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Items":
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			if webHeaderValue(fake.lastAuthHeader, "Token") != fake.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Views":
			fake.lastAuthHeader = r.Header.Get("X-Emby-Authorization")
			if webHeaderValue(fake.lastAuthHeader, "Token") != fake.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": fake.views})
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

func webHeaderValue(header, key string) string {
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

func (f *webFakeJellyfin) setMeStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meStatus = status
}

func (f *webFakeJellyfin) setQuickConnectApproved(approved bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.qcAuthenticated = approved
}

func (f *webFakeJellyfin) setQuickConnectInitiateStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.qcInitiateStatus = status
}

func (f *webFakeJellyfin) setQuickConnectPollStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.qcPollStatus = status
}

func (f *webFakeJellyfin) quickConnectCounts() (initiate, poll, authorize int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.qcInitiateHits, f.qcPollHits, f.qcAuthorizeHits
}

func (f *webFakeJellyfin) quickConnectInitiateDeviceID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastQCInitiateDevice
}

func (f *webFakeJellyfin) quickConnectHeaders() (initiate, poll, authorize string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastQCInitiateHeader, f.lastQCPollHeader, f.lastQCAuthorizeHeader
}

func (f *webFakeJellyfin) counts() (authHits, meHits, logoutCount int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.authHits, f.meHits, f.logoutCount
}

func newJellyfinWebHandler(t *testing.T, directory string) (http.Handler, *bytes.Buffer) {
	t.Helper()
	return newJellyfinWebHandlerWithOptions(t, directory, jellyfinsource.Options{
		PollInterval:        5 * time.Millisecond,
		PendingTTL:          2 * time.Second,
		MaxUnreachablePolls: 2,
	})
}

func newJellyfinWebHandlerWithOptions(t *testing.T, directory string, options jellyfinsource.Options) (http.Handler, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	handler, err := NewMulti(MultiConfig{
		Username:             "owner",
		Password:             "owner password",
		ReadingState:         filepath.Join(directory, "reading.json"),
		jellyfinQuickConnect: options,
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	return handler, logs
}

func jellyfinSourceLogin(t *testing.T, handler http.Handler, username, password string) *http.Cookie {
	t.Helper()
	request := loginPOST(t, handler, url.Values{"username": {username}, "password": {password}})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("login %s failed: %d %s", username, response.Code, response.Body.String())
	return nil
}

func jellyfinAPIRequest(handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

type storedJellyfinFile struct {
	Accounts map[string][]struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
		ServerURL        string `json:"server_url"`
		JellyfinUserID   string `json:"jellyfin_user_id"`
		JellyfinUserName string `json:"jellyfin_user_name"`
		DeviceID         string `json:"device_id"`
		AccessToken      string `json:"access_token"`
		NeedsReauth      bool   `json:"needs_reauth"`
		Views            []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			CollectionType string `json:"collection_type"`
			Count          int    `json:"count"`
		} `json:"views"`
		ViewsUpdatedAt string `json:"views_updated_at"`
	} `json:"accounts"`
}

func readStoredJellyfin(t *testing.T, directory string) (storedJellyfinFile, []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(directory, "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored storedJellyfinFile
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	return stored, raw
}

func TestJellyfinConnectionsRequireSessionCookie(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	handler, _ := newJellyfinWebHandler(t, directory)
	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
	if response.Code != http.StatusSeeOther || !strings.HasPrefix(response.Header().Get("Location"), "/login") {
		t.Fatalf("unauthenticated list = %d %q", response.Code, response.Header().Get("Location"))
	}
	request := httptest.NewRequest(http.MethodGet, "/api/jellyfin/connections", nil)
	request.SetBasicAuth("owner", "owner password")
	basic := httptest.NewRecorder()
	handler.ServeHTTP(basic, request)
	if basic.Code != http.StatusSeeOther {
		t.Fatalf("basic auth reached Jellyfin management: %d", basic.Code)
	}
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/jellyfin/connections/quick-connect", strings.NewReader(`{"server_url":"http://jellyfin.local:8096"}`)),
		httptest.NewRequest(http.MethodGet, "/api/jellyfin/connections/quick-connect/pending-id", nil),
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusSeeOther || !strings.HasPrefix(response.Header().Get("Location"), "/login") {
			t.Fatalf("unauthenticated %s %s = %d %q", request.Method, request.URL.Path, response.Code, response.Header().Get("Location"))
		}
	}
	basicQuickConnect := httptest.NewRequest(http.MethodPost, "/api/jellyfin/connections/quick-connect", strings.NewReader(`{"server_url":"http://jellyfin.local:8096"}`))
	basicQuickConnect.SetBasicAuth("owner", "owner password")
	basicQuickResponse := httptest.NewRecorder()
	handler.ServeHTTP(basicQuickResponse, basicQuickConnect)
	if basicQuickResponse.Code != http.StatusSeeOther {
		t.Fatalf("basic auth reached Quick Connect: %d", basicQuickResponse.Code)
	}
}

func TestJellyfinConnectionsAPIFullFlow(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	handler, logs := newJellyfinWebHandler(t, directory)
	cookie := jellyfinSourceLogin(t, handler, "owner", "owner password")

	empty := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie)
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != `{"items":[]}` {
		t.Fatalf("initial list = %d %s", empty.Code, empty.Body.String())
	}

	invalidURL := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections", `{"server_url":"ftp://example.com","username":"alice","password":"x"}`, cookie)
	if invalidURL.Code != http.StatusBadRequest {
		t.Fatalf("invalid URL = %d %s", invalidURL.Code, invalidURL.Body.String())
	}
	queryURL := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections", `{"server_url":"http://example.com/?x=1","username":"alice","password":"x"}`, cookie)
	if queryURL.Code != http.StatusBadRequest {
		t.Fatalf("query URL = %d %s", queryURL.Code, queryURL.Body.String())
	}

	wrong := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"wrong password"}`, cookie)
	if wrong.Code != http.StatusBadGateway || !strings.Contains(wrong.Body.String(), `"code":"jellyfin_reauth"`) || strings.Contains(wrong.Body.String(), "upstream-secret-body") {
		t.Fatalf("wrong password = %d %s", wrong.Code, wrong.Body.String())
	}
	if wrong.Code == http.StatusUnauthorized {
		t.Fatal("Jellyfin 401 became a Mochil 401")
	}

	unreachableServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	unreachableURL := unreachableServer.URL
	unreachableServer.Close()
	unreachable := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+unreachableURL+`","username":"alice","password":"jellyfin-password"}`, cookie)
	if unreachable.Code != http.StatusServiceUnavailable || !strings.Contains(unreachable.Body.String(), "Could not reach that Jellyfin server") {
		t.Fatalf("unreachable = %d %s", unreachable.Code, unreachable.Body.String())
	}

	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, cookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	for _, forbidden := range []string{"token-one", "jellyfin-password", "access_token", "device_id", "jellyfin_user_id"} {
		if strings.Contains(created.Body.String(), forbidden) || strings.Contains(empty.Body.String(), forbidden) {
			t.Fatalf("create response leaked %q: %s", forbidden, created.Body.String())
		}
	}
	var summary map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	id, _ := summary["id"].(string)
	if len(id) != 20 || summary["status"] != "connected" || summary["name"] != "127.0.0.1" || summary["jellyfin_user_name"] != "Alice" || summary["server_url"] != fake.server.URL {
		t.Fatalf("summary = %#v", summary)
	}

	info, err := os.Stat(filepath.Join(directory, "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("jellyfin-connections.json mode = %o, want 600", info.Mode().Perm())
	}
	stored, rawStore := readStoredJellyfin(t, directory)
	if len(stored.Accounts["owner"]) != 1 {
		t.Fatalf("stored connections = %#v", stored)
	}
	record := stored.Accounts["owner"][0]
	if record.AccessToken != "token-one" || len(record.DeviceID) != 32 || record.ID != id || !strings.Contains(string(rawStore), "token-one") {
		t.Fatalf("stored record = %#v", record)
	}

	listed := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"id":"`+id+`"`) || !strings.Contains(listed.Body.String(), `"status":"connected"`) {
		t.Fatalf("list = %d %s", listed.Code, listed.Body.String())
	}
	for _, secret := range []string{"token-one", record.DeviceID, record.JellyfinUserID, "jellyfin-password"} {
		if strings.Contains(listed.Body.String(), secret) {
			t.Fatalf("list response leaked %q: %s", secret, listed.Body.String())
		}
	}

	reauthed := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`/","username":"alice","password":"jellyfin-password"}`, cookie)
	if reauthed.Code != http.StatusCreated || !strings.Contains(reauthed.Body.String(), `"id":"`+id+`"`) {
		t.Fatalf("re-auth = %d %s", reauthed.Code, reauthed.Body.String())
	}
	if stored, _ := readStoredJellyfin(t, directory); len(stored.Accounts["owner"]) != 1 {
		t.Fatalf("re-auth duplicated connection: %#v", stored)
	}
	fake.mu.Lock()
	reusedDevice := fake.lastAuthDeviceID
	fake.mu.Unlock()
	if reusedDevice != record.DeviceID {
		t.Fatalf("re-auth DeviceId = %q, want %q", reusedDevice, record.DeviceID)
	}

	renamed := jellyfinAPIRequest(handler, http.MethodPatch, "/api/jellyfin/connections/"+id, `{"name":"Den"}`, cookie)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"name":"Den"`) {
		t.Fatalf("rename = %d %s", renamed.Code, renamed.Body.String())
	}
	if blank := jellyfinAPIRequest(handler, http.MethodPatch, "/api/jellyfin/connections/"+id, `{"name":"  "}`, cookie); blank.Code != http.StatusBadRequest {
		t.Fatalf("blank rename = %d %s", blank.Code, blank.Body.String())
	}
	if missing := jellyfinAPIRequest(handler, http.MethodPatch, "/api/jellyfin/connections/missing", `{"name":"X"}`, cookie); missing.Code != http.StatusNotFound {
		t.Fatalf("missing rename = %d %s", missing.Code, missing.Body.String())
	}

	refreshed := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/"+id+"/refresh", "", cookie)
	if refreshed.Code != http.StatusOK || !strings.Contains(refreshed.Body.String(), `"status":"connected"`) || strings.Contains(refreshed.Body.String(), "token-one") {
		t.Fatalf("refresh = %d %s", refreshed.Code, refreshed.Body.String())
	}
	if _, meHits, _ := fake.counts(); meHits != 1 {
		t.Fatalf("refresh me hits = %d", meHits)
	}

	fake.setMeStatus(http.StatusForbidden)
	expired := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/"+id+"/refresh", "", cookie)
	if expired.Code != http.StatusBadGateway || !strings.Contains(expired.Body.String(), `"code":"jellyfin_reauth"`) || !strings.Contains(expired.Body.String(), "sign-in expired") {
		t.Fatalf("expired refresh = %d %s", expired.Code, expired.Body.String())
	}
	if expired.Code == http.StatusUnauthorized {
		t.Fatal("Jellyfin 403 became a Mochil 401")
	}
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie); !strings.Contains(list.Body.String(), `"status":"reauth"`) {
		t.Fatalf("status after 403 = %s", list.Body.String())
	}
	stored, _ = readStoredJellyfin(t, directory)
	if len(stored.Accounts["owner"]) != 1 || !stored.Accounts["owner"][0].NeedsReauth {
		t.Fatalf("needs_reauth was not persisted: %#v", stored)
	}

	fake.setMeStatus(0)
	if recovered := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/"+id+"/refresh", "", cookie); recovered.Code != http.StatusOK || !strings.Contains(recovered.Body.String(), `"status":"connected"`) {
		t.Fatalf("recovery refresh = %d %s", recovered.Code, recovered.Body.String())
	}

	fake.setMeStatus(http.StatusInternalServerError)
	unreachableRefresh := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/"+id+"/refresh", "", cookie)
	if unreachableRefresh.Code != http.StatusBadGateway || strings.Contains(unreachableRefresh.Body.String(), "upstream-secret-body") || strings.Contains(unreachableRefresh.Body.String(), fake.server.URL) {
		t.Fatalf("500 refresh = %d %s", unreachableRefresh.Code, unreachableRefresh.Body.String())
	}
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie); !strings.Contains(list.Body.String(), `"status":"unreachable"`) {
		t.Fatalf("status after 500 = %s", list.Body.String())
	}

	removed := jellyfinAPIRequest(handler, http.MethodDelete, "/api/jellyfin/connections/"+id, "", cookie)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", removed.Code, removed.Body.String())
	}
	if _, _, logouts := fake.counts(); logouts != 1 {
		t.Fatalf("logout count after delete = %d", logouts)
	}
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie); !strings.Contains(list.Body.String(), `"items":[]`) {
		t.Fatalf("list after delete = %s", list.Body.String())
	}
	_, rawStore = readStoredJellyfin(t, directory)
	if strings.Contains(string(rawStore), "token-one") {
		t.Fatal("removed connection token remained in store file")
	}
	for _, secret := range []string{"token-one", "jellyfin-password", record.DeviceID} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("logs leaked %q: %s", secret, logs.String())
		}
	}
}

func TestJellyfinConnectionsPersistAcrossRestart(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	handler, _ := newJellyfinWebHandler(t, directory)
	cookie := jellyfinSourceLogin(t, handler, "owner", "owner password")
	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, cookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() }); ok {
		closer.Close()
	}

	restarted, _ := newJellyfinWebHandler(t, directory)
	restartedCookie := jellyfinSourceLogin(t, restarted, "owner", "owner password")
	listed := jellyfinAPIRequest(restarted, http.MethodGet, "/api/jellyfin/connections", "", restartedCookie)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"id":"`+summary.ID+`"`) || !strings.Contains(listed.Body.String(), `"status":"connected"`) {
		t.Fatalf("list after restart = %d %s", listed.Code, listed.Body.String())
	}
	if refreshed := jellyfinAPIRequest(restarted, http.MethodPost, "/api/jellyfin/connections/"+summary.ID+"/refresh", "", restartedCookie); refreshed.Code != http.StatusOK {
		t.Fatalf("refresh after restart = %d %s", refreshed.Code, refreshed.Body.String())
	}
}

func TestJellyfinConnectionsRejectLoopbackByDefault(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "")
	fake := newWebFakeJellyfin(t)
	handler, _ := newJellyfinWebHandler(t, t.TempDir())
	cookie := jellyfinSourceLogin(t, handler, "owner", "owner password")
	response := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, cookie)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "not allowed") {
		t.Fatalf("loopback add = %d %s", response.Code, response.Body.String())
	}
	if authHits, _, _ := fake.counts(); authHits != 0 {
		t.Fatalf("blocked loopback reached Jellyfin %d times", authHits)
	}
}

func TestDeletingAccountRemovesItsJellyfinConnections(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	handler, _ := newJellyfinWebHandler(t, directory)
	ownerCookie := jellyfinSourceLogin(t, handler, "owner", "owner password")

	createReader := jellyfinAPIRequest(handler, http.MethodPost, "/api/accounts", `{"username":"reader","password":"reader password","role":"user"}`, ownerCookie)
	if createReader.Code != http.StatusCreated {
		t.Fatalf("create reader = %d %s", createReader.Code, createReader.Body.String())
	}
	var readerIdentity struct {
		ID string `json:"ID"`
	}
	if err := json.Unmarshal(createReader.Body.Bytes(), &readerIdentity); err != nil || readerIdentity.ID == "" {
		t.Fatalf("reader identity = %s, err=%v", createReader.Body.String(), err)
	}
	readerCookie := jellyfinSourceLogin(t, handler, "reader", "reader password")

	readerConnection := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, readerCookie)
	if readerConnection.Code != http.StatusCreated {
		t.Fatalf("reader add = %d %s", readerConnection.Code, readerConnection.Body.String())
	}
	readerPending := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		`{"server_url":"`+fake.server.URL+`"}`, readerCookie)
	if readerPending.Code != http.StatusCreated {
		t.Fatalf("reader quick connect start = %d %s", readerPending.Code, readerPending.Body.String())
	}
	var readerPendingBody struct {
		PendingID string `json:"pending_id"`
	}
	if err := json.Unmarshal(readerPending.Body.Bytes(), &readerPendingBody); err != nil || readerPendingBody.PendingID == "" {
		t.Fatalf("reader quick connect pending = %s err=%v", readerPending.Body.String(), err)
	}
	waitForQuickConnectPolls(t, fake, 1)
	ownerConnection := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, ownerCookie)
	if ownerConnection.Code != http.StatusCreated {
		t.Fatalf("owner add = %d %s", ownerConnection.Code, ownerConnection.Body.String())
	}

	disabled := jellyfinAPIRequest(handler, http.MethodPatch, "/api/accounts", `{"id":"`+readerIdentity.ID+`","action":"disable"}`, ownerCookie)
	if disabled.Code != http.StatusNoContent {
		t.Fatalf("disable reader = %d %s", disabled.Code, disabled.Body.String())
	}
	stored, _ := readStoredJellyfin(t, directory)
	totalConnections := 0
	for _, connections := range stored.Accounts {
		totalConnections += len(connections)
	}
	if len(stored.Accounts[readerIdentity.ID]) != 1 || totalConnections != 2 {
		t.Fatalf("disable did not leave connection records: %#v", stored)
	}
	if _, _, logouts := fake.counts(); logouts != 0 {
		t.Fatalf("disable logged out Jellyfin sessions: %d", logouts)
	}

	deleted := jellyfinAPIRequest(handler, http.MethodDelete, "/api/accounts/"+readerIdentity.ID, `{"confirmation":"reader"}`, ownerCookie)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete reader = %d %s", deleted.Code, deleted.Body.String())
	}
	stored, raw := readStoredJellyfin(t, directory)
	totalConnections = 0
	for _, connections := range stored.Accounts {
		totalConnections += len(connections)
	}
	if len(stored.Accounts[readerIdentity.ID]) != 0 {
		t.Fatalf("deleted account kept Jellyfin connections: %#v", stored)
	}
	if totalConnections != 1 {
		t.Fatalf("deleting reader touched owner connections: %#v", stored)
	}
	if strings.Count(string(raw), "token-one") != 1 {
		t.Fatalf("deleted account's token remained in store: %s", raw)
	}
	if _, _, logouts := fake.counts(); logouts != 1 {
		t.Fatalf("delete account logouts = %d, want 1", logouts)
	}
	// Observation window, not a wait for work to finish: a poller that outlived the
	// deleted account would poll again every 5ms. A busy host only risks passing
	// this too early, never failing it.
	time.Sleep(20 * time.Millisecond)
	_, pollHits, _ := fake.quickConnectCounts()
	time.Sleep(40 * time.Millisecond)
	if _, pollHitsLater, _ := fake.quickConnectCounts(); pollHitsLater != pollHits {
		t.Fatalf("deleted account's Quick Connect poller kept running: %d -> %d", pollHits, pollHitsLater)
	}
}

type webQuickConnectStatus struct {
	PendingID    string `json:"pending_id"`
	Code         string `json:"code"`
	Status       string `json:"status"`
	ConnectionID string `json:"connection_id"`
	ExpiresAt    string `json:"expires_at"`
	Error        string `json:"error"`
}

func waitForQuickConnectPolls(t *testing.T, fake *webFakeJellyfin, want int) {
	t.Helper()
	deadline := time.Now().Add(testWaitLimit)
	for {
		_, polls, _ := fake.quickConnectCounts()
		if polls >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Quick Connect polls = %d, want at least %d", polls, want)
		}
		// Poll interval inside this wait-for-condition helper.
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForWebQuickState(t *testing.T, handler http.Handler, cookie *http.Cookie, pendingID, want string) (webQuickConnectStatus, string, int) {
	t.Helper()
	deadline := time.Now().Add(testWaitLimit)
	var lastBody string
	var lastCode int
	for {
		response := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections/quick-connect/"+pendingID, "", cookie)
		lastCode = response.Code
		lastBody = response.Body.String()
		if response.Code == http.StatusOK {
			var status webQuickConnectStatus
			if err := json.Unmarshal(response.Body.Bytes(), &status); err == nil && status.Status == want {
				return status, lastBody, lastCode
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("Quick Connect %s did not reach %q; last %d %s", pendingID, want, lastCode, lastBody)
		}
		// Poll interval inside this wait-for-condition helper.
		time.Sleep(10 * time.Millisecond)
	}
}

func TestJellyfinQuickConnectFlowAndReauthKeepID(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	handler, logs := newJellyfinWebHandler(t, directory)
	cookie := jellyfinSourceLogin(t, handler, "owner", "owner password")

	started := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		`{"server_url":"`+fake.server.URL+`/"}`, cookie)
	if started.Code != http.StatusCreated {
		t.Fatalf("quick connect start = %d %s", started.Code, started.Body.String())
	}
	var startBody webQuickConnectStatus
	if err := json.Unmarshal(started.Body.Bytes(), &startBody); err != nil {
		t.Fatalf("start body %s: %v", started.Body.String(), err)
	}
	if startBody.Status != "pending" || startBody.Code != "627 384" || startBody.PendingID == "" || startBody.ExpiresAt == "" || startBody.ConnectionID != "" {
		t.Fatalf("quick connect start = %#v", startBody)
	}
	if _, err := time.Parse(time.RFC3339Nano, startBody.ExpiresAt); err != nil {
		t.Fatalf("expires_at %q: %v", startBody.ExpiresAt, err)
	}
	for _, forbidden := range []string{fake.qcSecret, fake.qcToken, "secret"} {
		if strings.Contains(started.Body.String(), forbidden) {
			t.Fatalf("start response leaked %q: %s", forbidden, started.Body.String())
		}
	}

	pending := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections/quick-connect/"+startBody.PendingID, "", cookie)
	if pending.Code != http.StatusOK || !strings.Contains(pending.Body.String(), `"status":"pending"`) || strings.Contains(pending.Body.String(), fake.qcSecret) {
		t.Fatalf("pending status = %d %s", pending.Code, pending.Body.String())
	}
	if unknown := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections/quick-connect/unknown-pending", "", cookie); unknown.Code != http.StatusOK || !strings.Contains(unknown.Body.String(), `"status":"expired"`) {
		t.Fatalf("unknown pending status = %d %s", unknown.Code, unknown.Body.String())
	}

	fake.setQuickConnectApproved(true)
	authorized, authorizedBody, _ := waitForWebQuickState(t, handler, cookie, startBody.PendingID, "authorized")
	normalized, _ := jellyfinsource.NormalizeURL(fake.server.URL)
	wantID := jellyfinsource.ConnectionID("owner", normalized, fake.qcUserID)
	if authorized.ConnectionID != wantID || authorized.Error != "" {
		t.Fatalf("authorized status = %#v, want connection %s", authorized, wantID)
	}
	for _, forbidden := range []string{fake.qcSecret, fake.qcToken, "secret"} {
		if strings.Contains(authorizedBody, forbidden) {
			t.Fatalf("authorized status leaked %q: %s", forbidden, authorizedBody)
		}
	}

	listed := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"id":"`+wantID+`"`) || !strings.Contains(listed.Body.String(), `"status":"connected"`) {
		t.Fatalf("list after quick connect = %d %s", listed.Code, listed.Body.String())
	}
	for _, forbidden := range []string{fake.qcSecret, fake.qcToken, "device_id", "access_token"} {
		if strings.Contains(listed.Body.String(), forbidden) {
			t.Fatalf("list leaked %q: %s", forbidden, listed.Body.String())
		}
	}
	stored, raw := readStoredJellyfin(t, directory)
	if len(stored.Accounts["owner"]) != 1 {
		t.Fatalf("stored quick connect connections = %#v", stored)
	}
	record := stored.Accounts["owner"][0]
	if record.ID != wantID || record.AccessToken != fake.qcToken || len(record.DeviceID) != 32 {
		t.Fatalf("stored quick connect record = %#v", record)
	}
	if len(record.Views) != 2 || record.Views[0].ID != "view-movies" || record.Views[0].Count != 3 || record.Views[1].ID != "view-tv" || record.Views[1].Count != 2 || record.ViewsUpdatedAt == "" {
		t.Fatalf("Quick Connect did not cache views/counts: %#v", record)
	}
	libraries := jellyfinAPIRequest(handler, http.MethodGet, "/api/libraries", "", cookie)
	if libraries.Code != http.StatusOK {
		t.Fatalf("libraries after quick connect = %d %s", libraries.Code, libraries.Body.String())
	}
	var listedLibraries []struct {
		ID    string `json:"id"`
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal(libraries.Body.Bytes(), &listedLibraries); err != nil {
		t.Fatalf("libraries body %s: %v", libraries.Body.String(), err)
	}
	moviesID := jellyfinsource.LibraryID(wantID, "view-movies")
	tvID := jellyfinsource.LibraryID(wantID, "view-tv")
	if len(listedLibraries) != 3 ||
		listedLibraries[0].ID != "books" ||
		listedLibraries[1].ID != moviesID || listedLibraries[1].Kind != "movies" || listedLibraries[1].Name != "Movies" || listedLibraries[1].Count != 3 ||
		listedLibraries[2].ID != tvID || listedLibraries[2].Kind != "tv" || listedLibraries[2].Name != "TV" || listedLibraries[2].Count != 2 {
		t.Fatalf("libraries immediately after quick connect = %#v", listedLibraries)
	}
	if strings.Contains(string(raw), fake.qcSecret) {
		t.Fatal("Quick Connect secret was written to the connection store")
	}
	initiateHeader, pollHeader, authorizeHeader := fake.quickConnectHeaders()
	if webHeaderValue(initiateHeader, "Token") != "" || webHeaderValue(pollHeader, "Token") != "" || webHeaderValue(authorizeHeader, "Token") != "" {
		t.Fatalf("Quick Connect sent a token before sign-in: %q %q %q", initiateHeader, pollHeader, authorizeHeader)
	}
	if webHeaderValue(initiateHeader, "DeviceId") != record.DeviceID || webHeaderValue(pollHeader, "DeviceId") != record.DeviceID || webHeaderValue(authorizeHeader, "DeviceId") != record.DeviceID {
		t.Fatalf("DeviceId changed across Quick Connect: %q %q %q", initiateHeader, pollHeader, authorizeHeader)
	}

	// A Jellyfin 403 on refresh marks the row reauth without a Mochil 401.
	fake.setMeStatus(http.StatusForbidden)
	expired := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/"+wantID+"/refresh", "", cookie)
	if expired.Code != http.StatusBadGateway || !strings.Contains(expired.Body.String(), `"code":"jellyfin_reauth"`) {
		t.Fatalf("refresh 403 = %d %s", expired.Code, expired.Body.String())
	}
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie); !strings.Contains(list.Body.String(), `"status":"reauth"`) {
		t.Fatalf("list after 403 = %s", list.Body.String())
	}

	// Sign in again with Quick Connect reuses the connection id and device id.
	fake.setMeStatus(0)
	fake.setQuickConnectApproved(false)
	reauth := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		`{"server_url":"`+fake.server.URL+`","connection_id":"`+wantID+`"}`, cookie)
	if reauth.Code != http.StatusCreated {
		t.Fatalf("reauth quick connect start = %d %s", reauth.Code, reauth.Body.String())
	}
	var reauthBody webQuickConnectStatus
	if err := json.Unmarshal(reauth.Body.Bytes(), &reauthBody); err != nil || reauthBody.PendingID == "" || reauthBody.Code != "627 384" {
		t.Fatalf("reauth start body = %s err=%v", reauth.Body.String(), err)
	}
	if got := fake.quickConnectInitiateDeviceID(); got != record.DeviceID {
		t.Fatalf("reauth initiate DeviceId = %q, want reused %q", got, record.DeviceID)
	}
	fake.setQuickConnectApproved(true)
	authorized, _, _ = waitForWebQuickState(t, handler, cookie, reauthBody.PendingID, "authorized")
	if authorized.ConnectionID != wantID {
		t.Fatalf("reauth connection id = %q, want %q", authorized.ConnectionID, wantID)
	}
	listed = jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie)
	if !strings.Contains(listed.Body.String(), `"id":"`+wantID+`"`) || !strings.Contains(listed.Body.String(), `"status":"connected"`) || strings.Count(listed.Body.String(), `"id":`) != 1 {
		t.Fatalf("list after quick connect reauth = %s", listed.Body.String())
	}
	stored, _ = readStoredJellyfin(t, directory)
	if len(stored.Accounts["owner"]) != 1 || stored.Accounts["owner"][0].NeedsReauth || stored.Accounts["owner"][0].DeviceID != record.DeviceID || stored.Accounts["owner"][0].AccessToken != fake.qcToken {
		t.Fatalf("stored after reauth = %#v", stored)
	}
	for _, secret := range []string{fake.qcSecret, fake.qcToken, "jellyfin-password"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("logs leaked %q: %s", secret, logs.String())
		}
	}
}

func TestJellyfinQuickConnectDisabledCancelAndExpiry(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	handler, logs := newJellyfinWebHandler(t, directory)
	cookie := jellyfinSourceLogin(t, handler, "owner", "owner password")

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		fake.setQuickConnectInitiateStatus(status)
		disabled := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
			`{"server_url":"`+fake.server.URL+`"}`, cookie)
		if disabled.Code != http.StatusBadGateway || !strings.Contains(disabled.Body.String(), `"code":"jellyfin_quick_connect_disabled"`) || !strings.Contains(disabled.Body.String(), "Quick Connect is disabled on this server") || !strings.Contains(disabled.Body.String(), "password") {
			t.Fatalf("disabled initiate %d = %d %s", status, disabled.Code, disabled.Body.String())
		}
		if disabled.Code == http.StatusUnauthorized {
			t.Fatal("Quick Connect disabled became a Mochil 401")
		}
		if strings.Contains(disabled.Body.String(), "upstream-secret-body") || strings.Contains(disabled.Body.String(), fake.qcSecret) {
			t.Fatalf("disabled initiate leaked upstream detail: %s", disabled.Body.String())
		}
	}
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie); !strings.Contains(list.Body.String(), `"items":[]`) {
		t.Fatalf("disabled Quick Connect stored a connection: %s", list.Body.String())
	}

	fake.setQuickConnectInitiateStatus(0)
	started := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		`{"server_url":"`+fake.server.URL+`"}`, cookie)
	if started.Code != http.StatusCreated {
		t.Fatalf("quick connect start = %d %s", started.Code, started.Body.String())
	}
	var startBody webQuickConnectStatus
	if err := json.Unmarshal(started.Body.Bytes(), &startBody); err != nil {
		t.Fatal(err)
	}
	cancelled := jellyfinAPIRequest(handler, http.MethodDelete, "/api/jellyfin/connections/quick-connect/"+startBody.PendingID, "", cookie)
	if cancelled.Code != http.StatusNoContent {
		t.Fatalf("cancel quick connect = %d %s", cancelled.Code, cancelled.Body.String())
	}
	if status := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections/quick-connect/"+startBody.PendingID, "", cookie); status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"status":"expired"`) {
		t.Fatalf("cancelled status = %d %s", status.Code, status.Body.String())
	}
	// Observation window, not a wait for work to finish: a poller that outlived the
	// cancel would poll again every 5ms. A busy host only risks passing this too
	// early, never failing it.
	time.Sleep(20 * time.Millisecond)
	_, pollHits, _ := fake.quickConnectCounts()
	time.Sleep(40 * time.Millisecond)
	if _, pollLater, _ := fake.quickConnectCounts(); pollLater != pollHits {
		t.Fatalf("cancelled Quick Connect poller kept running: %d -> %d", pollHits, pollLater)
	}

	// A 403 during polling means the server has Quick Connect disabled.
	fake.setQuickConnectPollStatus(http.StatusForbidden)
	pollDisabledStart := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		`{"server_url":"`+fake.server.URL+`"}`, cookie)
	if pollDisabledStart.Code != http.StatusCreated {
		t.Fatalf("poll-disabled start = %d %s", pollDisabledStart.Code, pollDisabledStart.Body.String())
	}
	var pollDisabledBody webQuickConnectStatus
	if err := json.Unmarshal(pollDisabledStart.Body.Bytes(), &pollDisabledBody); err != nil {
		t.Fatal(err)
	}
	failed, failedBody, _ := waitForWebQuickState(t, handler, cookie, pollDisabledBody.PendingID, "failed")
	if !strings.Contains(failed.Error, "Quick Connect is disabled on this server") || !strings.Contains(failed.Error, "password") {
		t.Fatalf("poll-disabled failed status = %#v", failed)
	}
	if strings.Contains(failedBody, fake.qcSecret) || strings.Contains(failedBody, "upstream-secret-body") {
		t.Fatalf("poll-disabled failed status leaked upstream detail: %s", failedBody)
	}
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", cookie); !strings.Contains(list.Body.String(), `"items":[]`) {
		t.Fatalf("poll-disabled Quick Connect stored a connection: %s", list.Body.String())
	}
	fake.setQuickConnectPollStatus(0)

	// Expiry removes the pending state and stops the poller.
	expiryDirectory := t.TempDir()
	expiryHandler, _ := newJellyfinWebHandlerWithOptions(t, expiryDirectory, jellyfinsource.Options{
		PollInterval:        5 * time.Millisecond,
		PendingTTL:          80 * time.Millisecond,
		MaxUnreachablePolls: 2,
	})
	expiryCookie := jellyfinSourceLogin(t, expiryHandler, "owner", "owner password")
	expiring := jellyfinAPIRequest(expiryHandler, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		`{"server_url":"`+fake.server.URL+`"}`, expiryCookie)
	if expiring.Code != http.StatusCreated {
		t.Fatalf("expiring quick connect start = %d %s", expiring.Code, expiring.Body.String())
	}
	var expiringBody webQuickConnectStatus
	if err := json.Unmarshal(expiring.Body.Bytes(), &expiringBody); err != nil {
		t.Fatal(err)
	}
	waitForWebQuickState(t, expiryHandler, expiryCookie, expiringBody.PendingID, "expired")
	// Observation window, not a wait for work to finish: a poller that outlived the
	// expiry would poll again every 5ms. A busy host only risks passing this too
	// early, never failing it.
	time.Sleep(20 * time.Millisecond)
	_, expiryPollHits, _ := fake.quickConnectCounts()
	time.Sleep(40 * time.Millisecond)
	if _, expiryPollLater, _ := fake.quickConnectCounts(); expiryPollLater != expiryPollHits {
		t.Fatalf("expired Quick Connect poller kept running: %d -> %d", expiryPollHits, expiryPollLater)
	}
	for _, secret := range []string{fake.qcSecret, fake.qcToken, "jellyfin-password"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("logs leaked %q: %s", secret, logs.String())
		}
	}
}
