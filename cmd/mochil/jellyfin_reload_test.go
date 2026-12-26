package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/appconfig"
	"mochil/internal/web"
)

type liveReloadJellyfin struct {
	server      *httptest.Server
	username    string
	password    string
	token       string
	userID      string
	userName    string
	authStarted chan struct{}
	authRelease chan struct{}
	once        sync.Once
}

func newLiveReloadJellyfin(t *testing.T, gate bool) *liveReloadJellyfin {
	t.Helper()
	fake := &liveReloadJellyfin{
		username: "alice",
		password: "jellyfin-password",
		token:    "live-reload-token",
		userID:   "jf-user-1",
		userName: "Alice",
	}
	if gate {
		fake.authStarted = make(chan struct{})
		fake.authRelease = make(chan struct{})
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName":
			if fake.authStarted != nil {
				fake.once.Do(func() { close(fake.authStarted) })
				<-fake.authRelease
			}
			var body struct {
				Username string `json:"Username"`
				Pw       string `json:"Pw"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Username != fake.username || body.Pw != fake.password {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": fake.token,
				"User":        map[string]string{"Id": fake.userID, "Name": fake.userName},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/Users/"+fake.userID+"/Views":
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *liveReloadJellyfin) releaseAuth() {
	if f.authStarted != nil {
		close(f.authRelease)
	}
}

func newLiveJellyfinApplication(t *testing.T) (*liveApplication, *appconfig.Config, string) {
	t.Helper()
	t.Setenv("MOCHIL_ALLOW_OPEN", "1")
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	root := t.TempDir()
	libraryPath := filepath.Join(root, "books")
	if err := os.MkdirAll(libraryPath, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "config.json")
	cfg := appconfig.Config{
		Listen: ":8080", ScanEvery: "0", CacheDirectory: filepath.Join(root, "data"),
		Libraries: []appconfig.Library{{
			ID: "books", Name: "Books", Kind: "books",
			Source:    appconfig.Source{Type: "filesystem", Path: libraryPath},
			Inference: appconfig.Inference{FolderLayout: "auto"},
		}},
	}
	initial, _ := json.Marshal(cfg)
	if err := saveConfig(configPath, initial); err != nil {
		t.Fatal(err)
	}
	runtime, err := configure(configPath, web.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	application := &liveApplication{
		ctx:        context.Background(),
		logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		configPath: configPath,
		current:    runtime,
	}
	handler, err := application.build(runtime)
	if err != nil {
		t.Fatal(err)
	}
	application.handler.Store(handler)
	t.Cleanup(application.close)
	return application, &cfg, configPath
}

func serveLiveJellyfinRequest(application *liveApplication, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	application.ServeHTTP(response, request)
	return response
}

func liveJellyfinConnectionID(t *testing.T, body string) string {
	t.Helper()
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &summary); err != nil || summary.ID == "" {
		t.Fatalf("connection response %q: %v", body, err)
	}
	return summary.ID
}

func countLiveJellyfinConnections(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stored struct {
		Accounts map[string][]json.RawMessage `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, connections := range stored.Accounts {
		total += len(connections)
	}
	return total
}

// A live settings apply builds the next handler while the old one is still
// finishing requests. A connection accepted through the old generation after
// the replacement opened the store must still be on disk after the new
// generation changes another connection.
func TestLiveApplySharesJellyfinConnectionStoreAcrossGenerations(t *testing.T) {
	firstFake := newLiveReloadJellyfin(t, false)
	slowFake := newLiveReloadJellyfin(t, true)
	application, cfg, _ := newLiveJellyfinApplication(t)
	cacheDirectory := cfg.CacheDirectory

	created := serveLiveJellyfinRequest(application, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, firstFake.server.URL))
	if created.Code != http.StatusCreated {
		t.Fatalf("initial connection = %d %s", created.Code, created.Body.String())
	}
	connectionA := liveJellyfinConnectionID(t, created.Body.String())

	// An old-generation sign-in is in flight while the reload builds and
	// publishes the replacement.
	slowDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		slowDone <- serveLiveJellyfinRequest(application, http.MethodPost, "/api/jellyfin/connections",
			fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, slowFake.server.URL))
	}()
	select {
	case <-slowFake.authStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("old generation sign-in never reached Jellyfin")
	}

	cfg.Libraries[0].Name = "Renamed Books"
	updated, _ := json.Marshal(cfg)
	result, err := application.apply(updated)
	if err != nil || !result.Applied {
		slowFake.releaseAuth()
		t.Fatalf("live apply = %#v, %v", result, err)
	}

	// The old generation's request now finishes and writes its connection.
	slowFake.releaseAuth()
	oldResponse := <-slowDone
	if oldResponse.Code != http.StatusCreated {
		t.Fatalf("old generation connection = %d %s", oldResponse.Code, oldResponse.Body.String())
	}
	connectionB := liveJellyfinConnectionID(t, oldResponse.Body.String())

	renamed := serveLiveJellyfinRequest(application, http.MethodPatch, "/api/jellyfin/connections/"+connectionA, `{"name":"Living room"}`)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"name":"Living room"`) {
		t.Fatalf("rename through new generation = %d %s", renamed.Code, renamed.Body.String())
	}
	storePath := filepath.Join(cacheDirectory, "jellyfin-connections.json")
	if total := countLiveJellyfinConnections(t, storePath); total != 2 {
		t.Fatalf("connections on disk = %d, want both %s and %s", total, connectionA, connectionB)
	}

	// A failed reload that tried to move the cache directory must leave the
	// running connection store usable.
	failed := *cfg
	failed.CacheDirectory = filepath.Join(cacheDirectory, "elsewhere")
	failedData, _ := json.Marshal(failed)
	if _, err := application.apply(failedData); err == nil {
		t.Fatal("cache-directory move was accepted")
	}
	afterFailed := serveLiveJellyfinRequest(application, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, firstFake.server.URL))
	if afterFailed.Code != http.StatusCreated {
		t.Fatalf("connection after failed reload = %d %s", afterFailed.Code, afterFailed.Body.String())
	}
	if total := countLiveJellyfinConnections(t, storePath); total != 2 {
		t.Fatalf("connections after failed reload = %d, want 2", total)
	}
}
