package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mochil/internal/video"
)

func TestLocalVideoItemLookup(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Arrival (2016).mp4"), []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := video.NewStore("movies", root, filepath.Join(t.TempDir(), "video.json"))
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	item := store.Items()[0]
	handler, err := NewMulti(MultiConfig{AllowOpen: true}, []Library{{ID: "movies", Name: "Movies", Kind: "movies", Video: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/videos?library=movies&item="+item.ID, nil))
	if response.Code != http.StatusOK || response.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("local item = %d total=%q %s", response.Code, response.Header().Get("X-Total-Count"), response.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["id"] != item.ID || items[0]["library_id"] != "movies" {
		t.Fatalf("local item body = %#v", items)
	}

	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/videos?library=movies&item=missing-item", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing local item = %d %s, want 404", missing.Code, missing.Body.String())
	}
}
