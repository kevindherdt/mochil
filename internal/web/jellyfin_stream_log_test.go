package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"mochil/internal/jellyfinsource"
)

func newLoggedJellyfinPlaybackHandler(t *testing.T, fake *webPlaybackFake, options jellyfinsource.Options) (http.Handler, *bytes.Buffer, string) {
	t.Helper()
	directory := t.TempDir()
	logs := &bytes.Buffer{}
	handler, err := NewMulti(MultiConfig{
		AllowOpen:            true,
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
	body := fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, fake.server.URL)
	created := webPlaybackDo(handler, http.MethodPost, "/api/jellyfin/connections", body, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create Jellyfin connection = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	return handler, logs, summary.ID
}

func playlistRouteWithSuffix(body, suffix string) string {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasSuffix(trimmed, suffix) {
			return trimmed
		}
	}
	return ""
}

func TestJellyfinStreamFailureLogsOneSafeWarningForFailedSegment(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, logs, connectionID := newLoggedJellyfinPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)

	index := webPlaybackDo(handler, http.MethodGet, "/api/video-hls/"+escapedMovies+"/movie-1/1/index.m3u8", "", nil)
	if index.Code != http.StatusOK {
		t.Fatalf("index = %d %s", index.Code, index.Body.String())
	}
	variantPath := playlistRouteWithSuffix(index.Body.String(), ".m3u8")
	if variantPath == "" {
		t.Fatalf("no variant route in %s", index.Body.String())
	}
	variant := webPlaybackDo(handler, http.MethodGet, variantPath, "", nil)
	if variant.Code != http.StatusOK {
		t.Fatalf("variant = %d %s", variant.Code, variant.Body.String())
	}
	segmentPath := playlistRouteWithSuffix(variant.Body.String(), ".ts")
	if segmentPath == "" {
		t.Fatalf("no segment route in %s", variant.Body.String())
	}

	fake.playlistStatus = http.StatusNotFound
	logs.Reset()
	failed := webPlaybackDo(handler, http.MethodGet, segmentPath+"?api_key=secret-segment-token&Account=alice", "", nil)
	if failed.Code == http.StatusOK {
		t.Fatalf("failed segment returned %d %s", failed.Code, failed.Body.String())
	}
	logText := logs.String()
	if strings.Count(logText, "jellyfin stream failed") != 1 {
		t.Fatalf("failed segment log count = %d, logs:\n%s", strings.Count(logText, "jellyfin stream failed"), logText)
	}
	for _, want := range []string{
		"level=WARN",
		"kind=segment",
		"library_id=" + moviesLibrary,
		"item_id=movie-1",
		"segment=0",
		"status=" + fmt.Sprint(jellyfinPlaybackErrorStatus(jellyfinsource.ErrBadResponse)),
		"error_class=bad_response",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("failed segment log missing %q: %s", want, logText)
		}
	}
	for _, forbidden := range []string{
		fake.token, fake.server.URL, "127.0.0.1", "secret-segment-token", "api_key", "alice", "jellyfin-password",
	} {
		if strings.Contains(logText, forbidden) {
			t.Fatalf("failed segment log leaked %q: %s", forbidden, logText)
		}
	}

	// Repeated failures for the same segment are collapsed instead of flooding the log.
	for attempt := 0; attempt < 3; attempt++ {
		_ = webPlaybackDo(handler, http.MethodGet, segmentPath, "", nil)
	}
	if count := strings.Count(logs.String(), "jellyfin stream failed"); count != 1 {
		t.Fatalf("repeated failed segments logged %d warnings, want 1:\n%s", count, logs.String())
	}
}

func TestJellyfinStreamFailureLogsDirectAndPlaylistKinds(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, logs, connectionID := newLoggedJellyfinPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)

	fake.directStatus = http.StatusInternalServerError
	logs.Reset()
	direct := webPlaybackDo(handler, http.MethodGet,
		"/videos/"+escapedMovies+"/movie-direct/stream.mp4?api_key=secret-direct-token&Account=alice", "", nil)
	if direct.Code == http.StatusOK {
		t.Fatalf("failed direct stream returned %d", direct.Code)
	}
	directLog := logs.String()
	for _, want := range []string{
		"level=WARN", "kind=direct", "library_id=" + moviesLibrary, "item_id=movie-direct",
		"status=" + fmt.Sprint(jellyfinPlaybackErrorStatus(jellyfinsource.ErrUnreachable)), "error_class=unreachable",
	} {
		if !strings.Contains(directLog, want) {
			t.Fatalf("failed direct log missing %q: %s", want, directLog)
		}
	}
	for _, forbidden := range []string{fake.token, fake.server.URL, "secret-direct-token", "api_key", "alice"} {
		if strings.Contains(directLog, forbidden) {
			t.Fatalf("failed direct log leaked %q: %s", forbidden, directLog)
		}
	}

	fake.playbackInfoStatus = http.StatusInternalServerError
	logs.Reset()
	playlist := webPlaybackDo(handler, http.MethodGet,
		"/api/video-hls/"+escapedMovies+"/movie-playlist/1/index.m3u8?api_key=secret-playlist-token&Account=alice", "", nil)
	if playlist.Code == http.StatusOK {
		t.Fatalf("failed playlist returned %d", playlist.Code)
	}
	playlistLog := logs.String()
	for _, want := range []string{
		"level=WARN", "kind=playlist", "library_id=" + moviesLibrary, "item_id=movie-playlist", "error_class=",
	} {
		if !strings.Contains(playlistLog, want) {
			t.Fatalf("failed playlist log missing %q: %s", want, playlistLog)
		}
	}
	for _, forbidden := range []string{fake.token, fake.server.URL, "secret-playlist-token", "api_key", "alice"} {
		if strings.Contains(playlistLog, forbidden) {
			t.Fatalf("failed playlist log leaked %q: %s", forbidden, playlistLog)
		}
	}
}

func TestJellyfinStreamFailureDoesNotLogClientCancellation(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, logs, connectionID := newLoggedJellyfinPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)

	logs.Reset()
	request := httptest.NewRequest(http.MethodGet,
		"/videos/"+escapedMovies+"/movie-cancelled/stream.mp4?api_key=secret-cancel-token", nil)
	ctx, cancel := context.WithCancel(request.Context())
	cancel()
	request = request.WithContext(ctx)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if logs.Len() != 0 {
		t.Fatalf("cancelled request logged: %s", logs.String())
	}
}
