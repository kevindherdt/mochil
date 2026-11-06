package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opdshelf/internal/audio"
)

func TestMusicNamesSuggestsFromTagsAndNeverTouchesAFile(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{"dl/a1.flac": "one", "dl/a2.flac": "two", "Artist A/Shared/02 - Second.flac": "blocker"}
	for relative, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, relative)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, relative), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := audio.NewStore("music", root, "")
	store.SetProber(albumDownloadProber{
		"a1.flac": {Title: "First", Artist: "Artist A", Album: "Shared", Track: 1},
		"a2.flac": {Title: "Second", Artist: "Artist A", Album: "Shared", Track: 2},
	})
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	m := &multiServer{libraries: []Library{{ID: "music", Kind: "music", SourcePath: root, Audio: store}}}
	var groupID string
	for _, item := range store.Items() {
		if strings.HasPrefix(item.Path, "dl/") {
			groupID = audioGroupItemID("music", "albums", item)
		}
	}
	response := httptest.NewRecorder()
	m.hermesMusicNames(response, httptest.NewRequest(http.MethodGet, "/api/hermes/music-names?library=music&group_id="+groupID, nil))
	if response.Code != http.StatusOK {
		t.Fatalf("%d %s", response.Code, response.Body)
	}
	var plan struct {
		Tracks  []struct{ From, To, Status, Problem string }
		Change  int
		Problem int
	}
	_ = json.Unmarshal(response.Body.Bytes(), &plan)
	if plan.Change != 1 || plan.Problem != 1 || plan.Tracks[0].To != "Artist A/Shared/01 - First.flac" || !strings.Contains(plan.Tracks[1].Problem, "already exists") {
		t.Fatalf("plan = %s", response.Body)
	}
	for relative, body := range files {
		if got, err := os.ReadFile(filepath.Join(root, relative)); err != nil || string(got) != body {
			t.Fatalf("%s was changed or removed", relative)
		}
	}
	missing := httptest.NewRecorder()
	m.hermesMusicNames(missing, httptest.NewRequest(http.MethodGet, "/api/hermes/music-names?library=music&group_id="+strings.Repeat("0", 32), nil))
	post := httptest.NewRecorder()
	m.hermesMusicNames(post, httptest.NewRequest(http.MethodPost, "/api/hermes/music-names?library=music&group_id="+groupID, nil))
	if missing.Code != http.StatusNotFound || post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("missing=%d post=%d", missing.Code, post.Code)
	}
}
