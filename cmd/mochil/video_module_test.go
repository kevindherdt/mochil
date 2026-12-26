package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mochil/internal/appconfig"
	"mochil/internal/jellyfinsource"
	"mochil/internal/web"
)

func liveModuleEnabled(t *testing.T, application *liveApplication, id string) bool {
	t.Helper()
	response := serveLiveJellyfinRequest(application, http.MethodGet, "/api/modules", "")
	if response.Code != http.StatusOK {
		t.Fatalf("modules = %d %s", response.Code, response.Body.String())
	}
	var modules []struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &modules); err != nil {
		t.Fatalf("modules body %s: %v", response.Body.String(), err)
	}
	for _, module := range modules {
		if module.ID == id {
			return module.Enabled
		}
	}
	t.Fatalf("modules answer has no %s entry", id)
	return false
}

func TestStoredJellyfinConnectionTurnsVideoOnAtConfigure(t *testing.T) {
	root := t.TempDir()
	libraryPath := filepath.Join(root, "books")
	if err := os.MkdirAll(libraryPath, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "config.json")
	cacheDirectory := filepath.Join(root, "data")
	cfg := appconfig.Config{
		Listen: ":8080", ScanEvery: "0", CacheDirectory: cacheDirectory,
		Libraries: []appconfig.Library{{
			ID: "books", Name: "Books", Kind: "books",
			Source:    appconfig.Source{Type: "filesystem", Path: libraryPath},
			Inference: appconfig.Inference{FolderLayout: "auto"},
		}},
	}
	data, _ := json.Marshal(cfg)
	if err := saveConfig(configPath, data); err != nil {
		t.Fatal(err)
	}
	withoutConnection, err := configure(configPath, web.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if withoutConnection.modules["video"] {
		t.Fatal("books only with no connection must keep video off")
	}
	if withoutConnection.explicitModules == nil {
		t.Fatal("explicit module switches must stay distinguishable from automatic ones")
	}

	store, err := jellyfinsource.Open(filepath.Join(cacheDirectory, "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	connection := jellyfinsource.Connection{
		ID: "connection-0000000001", Name: "Home", ServerURL: "http://jellyfin.example",
		JellyfinUserID: "jf-user-1", JellyfinUserName: "Alice",
		DeviceID: "0123456789abcdef0123456789abcdef", AccessToken: "stored-token", Views: []jellyfinsource.View{},
	}
	if _, err := store.Upsert("owner", connection, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	withConnection, err := configure(configPath, web.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !withConnection.modules["video"] {
		t.Fatal("a stored Jellyfin connection must count as video needed at boot")
	}

	cfg.Modules = map[string]bool{"video": false}
	explicitData, _ := json.Marshal(cfg)
	if err := saveConfig(configPath, explicitData); err != nil {
		t.Fatal(err)
	}
	explicitOff, err := configure(configPath, web.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if explicitOff.modules["video"] || explicitOff.explicitModules["video"] != false {
		t.Fatal("an explicit video off must win even with a stored connection")
	}
}

func TestLiveJellyfinConnectionDoesNotBuildVideoWhenSwitchedOff(t *testing.T) {
	t.Setenv("MOCHIL_ALLOW_OPEN", "1")
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newLiveReloadJellyfin(t, false)
	root := t.TempDir()
	libraryPath := filepath.Join(root, "books")
	if err := os.MkdirAll(libraryPath, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "config.json")
	cacheDirectory := filepath.Join(root, "data")
	cfg := appconfig.Config{
		Listen: ":8080", ScanEvery: "0", CacheDirectory: cacheDirectory,
		Libraries: []appconfig.Library{{
			ID: "books", Name: "Books", Kind: "books",
			Source:    appconfig.Source{Type: "filesystem", Path: libraryPath},
			Inference: appconfig.Inference{FolderLayout: "auto"},
		}},
		Modules: map[string]bool{"video": false},
	}
	data, _ := json.Marshal(cfg)
	if err := saveConfig(configPath, data); err != nil {
		t.Fatal(err)
	}
	runtime, err := configure(configPath, web.Config{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	application := &liveApplication{ctx: context.Background(), logger: slog.New(slog.NewTextHandler(io.Discard, nil)), configPath: configPath, current: runtime}
	handler, err := application.build(runtime)
	if err != nil {
		t.Fatal(err)
	}
	application.handler.Store(handler)
	t.Cleanup(application.close)

	created := serveLiveJellyfinRequest(application, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("add connection = %d %s", created.Code, created.Body.String())
	}
	if liveModuleEnabled(t, application, "video") {
		t.Fatal("explicitly switched off video must stay off after adding a connection")
	}
	libraries := serveLiveJellyfinRequest(application, http.MethodGet, "/api/libraries", "")
	if strings.Contains(libraries.Body.String(), "jellyfin-srv:") {
		t.Fatalf("switched-off video must not offer Jellyfin libraries: %s", libraries.Body.String())
	}
	if _, err := os.Stat(filepath.Join(cacheDirectory, "video-hls")); !os.IsNotExist(err) {
		t.Fatalf("switched-off video created its cache directory: %v", err)
	}
}

func TestLiveFirstConnectionTurnsVideoOnWithoutRestart(t *testing.T) {
	application, cfg, _ := newLiveJellyfinApplication(t)
	fake := newLiveReloadJellyfin(t, false)
	if liveModuleEnabled(t, application, "video") {
		t.Fatal("books only with no connection must start with video off")
	}
	if _, err := os.Stat(filepath.Join(cfg.CacheDirectory, "video-hls")); !os.IsNotExist(err) {
		t.Fatalf("an install without video libraries or connections created video caches: %v", err)
	}
	created := serveLiveJellyfinRequest(application, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("add connection = %d %s", created.Code, created.Body.String())
	}
	connectionID := liveJellyfinConnectionID(t, created.Body.String())
	if !liveModuleEnabled(t, application, "video") {
		t.Fatal("adding the first connection must turn video on without a restart")
	}
	removed := serveLiveJellyfinRequest(application, http.MethodDelete, "/api/jellyfin/connections/"+connectionID, "")
	if removed.Code != http.StatusNoContent {
		t.Fatalf("remove connection = %d %s", removed.Code, removed.Body.String())
	}
	if liveModuleEnabled(t, application, "video") {
		t.Fatal("removing the last connection must turn video off again")
	}
}
