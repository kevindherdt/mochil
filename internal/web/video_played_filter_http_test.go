package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mochil/internal/video"
)

func writeVideoFixtures(t *testing.T, files []string) *video.Store {
	t.Helper()
	root := t.TempDir()
	for _, name := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := video.NewStore("movies", root, "")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	return store
}

func putVideoProgressBody(t *testing.T, handler http.Handler, libraryID, itemID, body string) {
	t.Helper()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/video-progress/"+libraryID+"/"+itemID, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("put progress for %s = %d %s", itemID, response.Code, response.Body.String())
	}
}

func TestVideoPlayedFilterLocalMovies(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, name := range []string{"Alpha.mp4", "Beta.mp4", "Gamma.mp4"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := video.NewStore("movies", root, "")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{AllowOpen: true, VideoState: filepath.Join(t.TempDir(), "progress.json")},
		[]Library{{ID: "movies", Name: "Movies", Kind: "movies", Video: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, item := range store.Items() {
		ids[item.Title] = item.ID
	}
	putVideoProgressBody(t, handler, "movies", ids["Alpha"], `{"position_seconds":100,"duration_seconds":100,"finished":true}`)
	putVideoProgressBody(t, handler, "movies", ids["Beta"], `{"position_seconds":10,"duration_seconds":100}`)

	query := func(query string) ([]string, string) {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/videos?library=movies"+query, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("videos%s = %d %s", query, response.Code, response.Body.String())
		}
		var items []videoView
		if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		titles := make([]string, 0, len(items))
		for _, item := range items {
			titles = append(titles, item.Title)
		}
		return titles, response.Header().Get("X-Total-Count")
	}

	for _, tc := range []struct {
		query      string
		wantTitles []string
		wantTotal  string
	}{
		{"", []string{"Alpha", "Beta", "Gamma"}, "3"},
		{"&played=all", []string{"Alpha", "Beta", "Gamma"}, "3"},
		{"&played=unplayed", []string{"Beta", "Gamma"}, "2"},
		{"&played=played", []string{"Alpha"}, "1"},
		{"&played=unplayed&limit=1&offset=0", []string{"Beta"}, "2"},
		{"&played=unplayed&limit=1&offset=1", []string{"Gamma"}, "2"},
	} {
		titles, total := query(tc.query)
		if strings.Join(titles, ",") != strings.Join(tc.wantTitles, ",") || total != tc.wantTotal {
			t.Fatalf("videos%s = %v total=%q, want %v total=%q", tc.query, titles, total, tc.wantTitles, tc.wantTotal)
		}
	}
}

func TestVideoPlayedFilterLocalShowsUsesWholeShowFinishedState(t *testing.T) {
	t.Parallel()
	store := writeVideoFixtures(t, []string{
		"Alpha Show/Season 1/Alpha Show - S01E01 - One.mkv",
		"Alpha Show/Season 1/Alpha Show - S01E02 - Two.mkv",
		"Beta Show/Season 1/Beta Show - S01E01 - One.mkv",
		"Beta Show/Season 1/Beta Show - S01E02 - Two.mkv",
		"Gamma Show/Season 1/Gamma Show - S01E01 - One.mkv",
	})
	handler, err := NewMulti(MultiConfig{AllowOpen: true, VideoState: filepath.Join(t.TempDir(), "progress.json")},
		[]Library{{ID: "tv", Name: "TV", Kind: "tv", Video: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range store.Items() {
		switch {
		case item.Show == "Alpha Show":
			putVideoProgressBody(t, handler, "tv", item.ID, `{"position_seconds":100,"duration_seconds":100,"finished":true}`)
		case item.Show == "Beta Show" && item.Episode == 1:
			putVideoProgressBody(t, handler, "tv", item.ID, `{"position_seconds":100,"duration_seconds":100,"finished":true}`)
		case item.Show == "Beta Show" && item.Episode == 2:
			putVideoProgressBody(t, handler, "tv", item.ID, `{"position_seconds":10,"duration_seconds":100}`)
		}
	}

	query := func(query string) ([]string, string) {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/video-shows?library=tv"+query, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("video-shows%s = %d %s", query, response.Code, response.Body.String())
		}
		var shows []videoShowView
		if err := json.Unmarshal(response.Body.Bytes(), &shows); err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(shows))
		for _, show := range shows {
			names = append(names, show.Name)
		}
		return names, response.Header().Get("X-Total-Count")
	}

	for _, tc := range []struct {
		query     string
		wantNames []string
		wantTotal string
	}{
		{"", []string{"Alpha Show", "Beta Show", "Gamma Show"}, "3"},
		{"&played=all", []string{"Alpha Show", "Beta Show", "Gamma Show"}, "3"},
		{"&played=unplayed", []string{"Beta Show", "Gamma Show"}, "2"},
		{"&played=played", []string{"Alpha Show"}, "1"},
		{"&played=unplayed&limit=1&offset=1", []string{"Gamma Show"}, "2"},
	} {
		names, total := query(tc.query)
		if strings.Join(names, ",") != strings.Join(tc.wantNames, ",") || total != tc.wantTotal {
			t.Fatalf("video-shows%s = %v total=%q, want %v total=%q", tc.query, names, total, tc.wantNames, tc.wantTotal)
		}
	}
}
