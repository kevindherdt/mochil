package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"opdshelf/internal/audio"
)

func TestAudioCompatibilityHLSIsAdvertisedAndServed(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	root := t.TempDir()
	source := filepath.Join(root, "tone.wav")
	if output, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000", "-t", "0.5", source).CombinedOutput(); err != nil {
		t.Fatalf("generate: %v: %s", err, output)
	}
	store := audio.NewStore("music", root, filepath.Join(t.TempDir(), "cache.json"))
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	hls, err := audio.NewHLSStore(filepath.Join(t.TempDir(), "hls"), ffmpeg, 16<<20, 1)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{AudioHLS: hls}, []Library{{ID: "music", Name: "Music", Kind: "music", Audio: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer handler.(interface{ Close() }).Close()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/audio?library=music", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("catalogue = %d: %s", response.Code, response.Body.String())
	}
	var items []audioView
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || !strings.Contains(items[0].CompatibilityURL, "/api/audio-hls/music/") {
		t.Fatalf("items = %#v", items)
	}
	playlist := httptest.NewRecorder()
	handler.ServeHTTP(playlist, httptest.NewRequest(http.MethodGet, items[0].CompatibilityURL, nil))
	if playlist.Code != http.StatusOK || !strings.Contains(playlist.Body.String(), "/seg00000.m4s") {
		t.Fatalf("playlist = %d: %s", playlist.Code, playlist.Body.String())
	}
	if !strings.Contains(playlist.Body.String(), "/high/seg00000.m4s") {
		t.Fatalf("legacy playlist did not resolve to the high profile: %s", playlist.Body.String())
	}
	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, strings.Replace(items[0].CompatibilityURL, "/index.m3u8", "/ultra/index.m3u8", 1), nil))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid quality status = %d", invalid.Code)
	}
	segmentURL := strings.Split(strings.Split(playlist.Body.String(), "seg00000.m4s")[0], "\n")
	segment := segmentURL[len(segmentURL)-1] + "seg00000.m4s"
	media := httptest.NewRecorder()
	handler.ServeHTTP(media, httptest.NewRequest(http.MethodGet, segment, nil))
	if media.Code != http.StatusOK || media.Header().Get("Content-Type") != "audio/iso.segment" || media.Body.Len() == 0 {
		t.Fatalf("segment = %d type=%q bytes=%d body=%s", media.Code, media.Header().Get("Content-Type"), media.Body.Len(), media.Body.String())
	}
}
