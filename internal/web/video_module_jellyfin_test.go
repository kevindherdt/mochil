package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
)

func jellyfinVideoModulesState(t *testing.T, handler http.Handler) bool {
	t.Helper()
	response := webPlaybackDo(handler, http.MethodGet, "/api/modules", "", nil)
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
		if module.ID == "video" {
			return module.Enabled
		}
	}
	t.Fatal("modules answer has no video entry")
	return false
}

func TestJellyfinConnectionTurnsOnVideoModuleAtRuntime(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	directory := t.TempDir()
	fake := newWebPlaybackFake(t)
	fake.directOnly = true
	fake.itemHandler = func(url.Values) (int, any) {
		return http.StatusOK, map[string]any{
			"Items": []any{webItemJSON("movie-dynamic", "Dynamic Movie", map[string]any{
				"MediaSources": []any{map[string]any{
					"Id":        "source-dynamic",
					"Container": "mkv",
					"MediaStreams": []any{
						map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc"},
						map[string]any{"Index": 1, "Type": "Audio", "Codec": "truehd", "IsDefault": true},
					},
				}},
			})},
			"TotalRecordCount": 1,
		}
	}
	encoder := newDirectOnlyEncoder(t, false)
	var builds atomic.Int32
	handler, err := NewMulti(MultiConfig{
		AllowOpen:       true,
		ReadingState:    filepath.Join(directory, "reading.json"),
		VideoState:      filepath.Join(directory, "video-progress.json"),
		Modules:         map[string]bool{"video": false, "android": true},
		ExplicitModules: map[string]bool{},
		VideoFactory: func() *VideoServices {
			builds.Add(1)
			return &VideoServices{HLS: encoder.hls}
		},
		jellyfinQuickConnect: jellyfinsource.Options{
			PlaybackIdleTTL:       time.Minute,
			PlaybackSweepInterval: time.Minute,
		},
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handler.(interface{ Close() }).Close() })

	if jellyfinVideoModulesState(t, handler) {
		t.Fatal("video must stay off with only books and no Jellyfin connection")
	}
	if builds.Load() != 0 {
		t.Fatal("no connection must not construct the video runtime")
	}

	created := webPlaybackDo(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("add connection = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil || summary.ID == "" {
		t.Fatalf("connection response %s: %v", created.Body.String(), err)
	}
	if !jellyfinVideoModulesState(t, handler) {
		t.Fatal("adding the first Jellyfin connection must turn video on without a restart")
	}
	if builds.Load() != 1 {
		t.Fatalf("video runtime builds = %d, want 1", builds.Load())
	}

	libraryID := "jellyfin-srv:" + summary.ID + ":view-movies"
	libraries := webPlaybackDo(handler, http.MethodGet, "/api/libraries", "", nil)
	if libraries.Code != http.StatusOK || !strings.Contains(libraries.Body.String(), libraryID) {
		t.Fatalf("libraries = %d %s", libraries.Code, libraries.Body.String())
	}
	videos := webPlaybackDo(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(libraryID), "", nil)
	if videos.Code != http.StatusOK || !strings.Contains(videos.Body.String(), `"title":"Dynamic Movie"`) {
		t.Fatalf("videos = %d %s", videos.Code, videos.Body.String())
	}

	escapedLibrary := url.PathEscape(libraryID)
	stream := webPlaybackDo(handler, http.MethodGet, "/videos/"+escapedLibrary+"/movie-dynamic/stream.mp4", "",
		map[string]string{"Range": "bytes=0-3"})
	if stream.Code != http.StatusPartialContent || stream.Body.String() != "0123" {
		t.Fatalf("direct stream = %d %q", stream.Code, stream.Body.String())
	}

	playlistPath := "/api/video-hls/" + escapedLibrary + "/movie-dynamic/1/index.m3u8"
	playlist := webPlaybackDo(handler, http.MethodGet, playlistPath, "", nil)
	if playlist.Code != http.StatusOK || !strings.Contains(playlist.Body.String(), "/api/video-hls/") {
		t.Fatalf("fallback playlist = %d %s", playlist.Code, playlist.Body.String())
	}
	routes := jellyfinPlaylistRoutePattern.FindAllString(playlist.Body.String(), -1)
	if len(routes) == 0 {
		t.Fatalf("fallback playlist has no segment route: %s", playlist.Body.String())
	}
	segment := webPlaybackDo(handler, http.MethodGet, routes[0], "", map[string]string{"Range": "bytes=0-3"})
	if segment.Code != http.StatusPartialContent || segment.Body.String() != "fake" {
		t.Fatalf("fallback segment = %d %q", segment.Code, segment.Body.String())
	}
	if stop := webPlaybackDo(handler, http.MethodPost, playlistPath, "", nil); stop.Code != http.StatusNoContent {
		t.Fatalf("stop fallback playback = %d", stop.Code)
	}

	removed := webPlaybackDo(handler, http.MethodDelete, "/api/jellyfin/connections/"+summary.ID, "", nil)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("remove connection = %d %s", removed.Code, removed.Body.String())
	}
	if jellyfinVideoModulesState(t, handler) {
		t.Fatal("removing the last Jellyfin connection must turn video off again")
	}
	afterRemove := webPlaybackDo(handler, http.MethodGet, "/api/libraries", "", nil)
	if afterRemove.Code != http.StatusOK || strings.Contains(afterRemove.Body.String(), "jellyfin-srv:") {
		t.Fatalf("libraries after removal = %d %s", afterRemove.Code, afterRemove.Body.String())
	}
	if listed := webPlaybackDo(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(libraryID), "", nil); listed.Code != http.StatusNotFound {
		t.Fatalf("videos after removal = %d %s, want 404", listed.Code, listed.Body.String())
	}
}

func TestExplicitlyDisabledVideoStaysOffAndHidesJellyfinLibraries(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	directory := t.TempDir()
	fake := newWebPlaybackFake(t)
	var builds atomic.Int32
	handler, err := NewMulti(MultiConfig{
		AllowOpen:       true,
		ReadingState:    filepath.Join(directory, "reading.json"),
		Modules:         map[string]bool{"video": false, "android": true},
		ExplicitModules: map[string]bool{"video": false},
		VideoFactory: func() *VideoServices {
			builds.Add(1)
			return &VideoServices{}
		},
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handler.(interface{ Close() }).Close() })

	created := webPlaybackDo(handler, http.MethodPost, "/api/jellyfin/connections",
		`{"server_url":"`+fake.server.URL+`","username":"alice","password":"jellyfin-password"}`, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("add connection = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil || summary.ID == "" {
		t.Fatalf("connection response %s: %v", created.Body.String(), err)
	}
	if jellyfinVideoModulesState(t, handler) {
		t.Fatal("an explicit off must win over the Jellyfin connection")
	}
	if builds.Load() != 0 {
		t.Fatal("a switched-off video module must not construct its runtime")
	}
	libraries := webPlaybackDo(handler, http.MethodGet, "/api/libraries", "", nil)
	if libraries.Code != http.StatusOK || strings.Contains(libraries.Body.String(), "jellyfin-srv:") {
		t.Fatalf("libraries with video off = %d %s", libraries.Code, libraries.Body.String())
	}
	libraryID := "jellyfin-srv:" + summary.ID + ":view-movies"
	if response := webPlaybackDo(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(libraryID), "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("video request with video off = %d %s", response.Code, response.Body.String())
	}
}

func TestRemovingStoredConnectionTurnsVideoBackOffDespiteBootSnapshot(t *testing.T) {
	directory := t.TempDir()
	store, err := jellyfinsource.Open(filepath.Join(directory, "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	connection := jellyfinsource.Connection{
		ID: "connection-0000000001", Name: "Home", ServerURL: "http://jellyfin.example",
		JellyfinUserID: "jf-user-1", JellyfinUserName: "Alice",
		DeviceID: "0123456789abcdef0123456789abcdef", AccessToken: "stored-token", Views: []jellyfinsource.View{},
	}
	if _, err := store.Upsert("default", connection, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	var builds atomic.Int32
	handler, err := NewMulti(MultiConfig{
		AllowOpen:    true,
		ReadingState: filepath.Join(directory, "reading.json"),
		// These mirror boot: Modules counted the stored connection, while the
		// library/explicit base did not.
		Modules:         map[string]bool{"video": true, "android": true},
		BaseModules:     map[string]bool{"video": false, "android": true},
		ExplicitModules: map[string]bool{},
		VideoFactory: func() *VideoServices {
			builds.Add(1)
			return &VideoServices{}
		},
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handler.(interface{ Close() }).Close() })
	if !jellyfinVideoModulesState(t, handler) {
		t.Fatal("a stored connection needs video at boot")
	}
	removed := webPlaybackDo(handler, http.MethodDelete, "/api/jellyfin/connections/"+connection.ID, "", nil)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("remove stored connection = %d %s", removed.Code, removed.Body.String())
	}
	if jellyfinVideoModulesState(t, handler) {
		t.Fatal("removing the last stored connection must turn video off again")
	}
	if builds.Load() != 1 {
		t.Fatalf("video runtime builds = %d, want 1", builds.Load())
	}
}

func TestNoVideoLibrariesAndNoConnectionNeverStartsVideo(t *testing.T) {
	directory := t.TempDir()
	var builds atomic.Int32
	handler, err := NewMulti(MultiConfig{
		AllowOpen:       true,
		ReadingState:    filepath.Join(directory, "reading.json"),
		Modules:         map[string]bool{"video": false, "android": true},
		ExplicitModules: map[string]bool{},
		VideoFactory: func() *VideoServices {
			builds.Add(1)
			return &VideoServices{}
		},
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handler.(interface{ Close() }).Close() })

	if jellyfinVideoModulesState(t, handler) {
		t.Fatal("video must be off without video libraries or connections")
	}
	if response := webPlaybackDo(handler, http.MethodGet, "/api/videos?library=missing", "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("video request = %d %s", response.Code, response.Body.String())
	}
	if builds.Load() != 0 {
		t.Fatalf("video runtime builds = %d, want 0", builds.Load())
	}
}
