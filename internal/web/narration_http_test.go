package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opdshelf/internal/narration"
)

// A stand-in for the Pocket runtime: an "interpreter" that ignores the worker
// script it is given and answers the protocol with silence.
func fakeNarrationRuntime(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	worker := filepath.Join(dir, "worker.py")
	script := `
import sys, json, base64
print(json.dumps({"ready": True, "sample_rate": 8000}), flush=True)
for line in sys.stdin:
    r = json.loads(line)
    pcm = bytes(1600)
    print(json.dumps({"id": r["id"], "ok": True, "sample_rate": 8000, "pcm": base64.b64encode(pcm).decode()}), flush=True)
`
	if err := os.WriteFile(worker, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(dir, "python")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec python3 -u "+worker+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return wrapper
}

func narrationServer(t *testing.T, modules map[string]bool, config narration.Config) *multiServer {
	t.Helper()
	handler, err := NewMulti(MultiConfig{Modules: modules, Narration: config, ReadingState: filepath.Join(t.TempDir(), "reading.json")},
		nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return handler.(*managedHandler).Handler.(*multiServer)
}

func TestNarrationRoutesAreGoneWhenTheModuleIsOff(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": false}, narration.Config{})
	for _, path := range []string{"/api/narration/status", "/api/narration/speak"} {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s with the module off: %d", path, w.Code)
		}
	}
	if m.narration != nil {
		t.Fatal("no engine may exist while the module is off")
	}
}

func TestNarrationWithoutARuntimeSaysSo(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{})
	status := httptest.NewRecorder()
	m.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/narration/status", nil))
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"available":false`) {
		t.Fatalf("status: %d %s", status.Code, status.Body.String())
	}
	speak := httptest.NewRecorder()
	m.ServeHTTP(speak, httptest.NewRequest(http.MethodPost, "/api/narration/speak", strings.NewReader(`{"text":"Hello."}`)))
	if speak.Code != http.StatusServiceUnavailable {
		t.Fatalf("speak without a runtime: %d", speak.Code)
	}
}

func TestNarrationSpeaksThroughTheRuntime(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntime(t)})
	t.Cleanup(m.narration.Close)
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/narration/speak", strings.NewReader(body)))
		return w
	}
	ok := post(`{"text":"The lantern swung.","voice":"cosette"}`)
	if ok.Code != http.StatusOK || ok.Header().Get("Content-Type") != "audio/wav" || !strings.HasPrefix(ok.Body.String(), "RIFF") {
		t.Fatalf("speak: %d %q", ok.Code, ok.Header().Get("Content-Type"))
	}
	if ok.Header().Get("X-Audio-Seconds") != "0.10" {
		t.Fatalf("duration header %q", ok.Header().Get("X-Audio-Seconds"))
	}
	for body, want := range map[string]int{
		`{"text":"Hi.","voice":"../../etc/passwd"}`: http.StatusBadRequest,
		`{"text":""}`: http.StatusBadRequest,
		`not json`:    http.StatusBadRequest,
		`{"text":"` + strings.Repeat("a", narration.MaxTextBytes+1) + `"}`: http.StatusRequestEntityTooLarge,
	} {
		if got := post(body).Code; got != want {
			t.Errorf("%.30q: got %d, want %d", body, got, want)
		}
	}
	status := httptest.NewRecorder()
	m.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/narration/status", nil))
	if !strings.Contains(status.Body.String(), `"available":true`) || !strings.Contains(status.Body.String(), `"cosette"`) {
		t.Fatalf("status: %s", status.Body.String())
	}
}
