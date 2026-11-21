package web

// Phase 1 (plan docs/rewrite-plan.md §8): the new app is served at /next/ until cutover (§11). These tests pin
// three behaviours that matter and are easy to silently break: the SPA fallback (a client-side route must still
// get index.html, not a 404), the long-lived cache on built, content-hashed assets, and that /next/ loads even
// with no session — the new app's login screen lives inside the same bundle as everything else, unlike the
// legacy server-rendered /login, so the shell itself must be reachable before any auth decision is made.
//
// These run against whatever is actually built into internal/web/static/next/ at test time. In this repo that is
// gitignored (built by `npm run build` in web/, see web/vite.config.ts), so on a checkout where web/ has never
// been built, TestNextAppFallsBackToIndexWhenUnbuilt is the one that actually exercises real behaviour; the
// others skip with a clear reason rather than failing on an environment difference that isn't a bug.
import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func nextAppBuilt(t *testing.T) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join("static", "next", "index.html"))
	return err == nil
}

func TestNextAppServesIndexAndFallsBackForClientRoutes(t *testing.T) {
	if !nextAppBuilt(t) {
		t.Skip("internal/web/static/next/ not built — run `npm run build` in web/ first")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := NewMulti(MultiConfig{AllowOpen: true}, nil, logger)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/next/", "/next/__gallery", "/next/library/books/discover"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, recorder.Code)
		}
		if recorder.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store (index.html must never be cached, it names the\n"+
				"current content-hashed assets)", path, recorder.Header().Get("Cache-Control"))
		}
	}
}

func TestNextAppCachesHashedAssetsForever(t *testing.T) {
	if !nextAppBuilt(t) {
		t.Skip("internal/web/static/next/ not built — run `npm run build` in web/ first")
	}
	entries, err := os.ReadDir(filepath.Join("static", "next", "assets"))
	if err != nil || len(entries) == 0 {
		t.Skip("no built assets to check")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := NewMulti(MultiConfig{AllowOpen: true}, nil, logger)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/next/assets/"+entries[0].Name(), nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /next/assets/%s = %d, want 200", entries[0].Name(), recorder.Code)
	}
	if recorder.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable (Vite names this file by content hash, so it is safe to\n"+
			"cache forever — the name changes when the content does)", recorder.Header().Get("Cache-Control"))
	}
}

func TestNextAppReachableWithNoSession(t *testing.T) {
	if !nextAppBuilt(t) {
		t.Skip("internal/web/static/next/ not built — run `npm run build` in web/ first")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// The walled configuration (no AllowOpen): a legacy page like /login would still answer here, and /next/
	// must too, since the login screen for the new app lives inside the same bundle as every other screen.
	handler, err := NewMulti(MultiConfig{Username: "owner", Password: "owner password"}, nil, logger)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/next/", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("/next/ under the auth wall with no session = %d, want 200", recorder.Code)
	}
}

func TestNextAppFallsBackToIndexWhenUnbuilt(t *testing.T) {
	if nextAppBuilt(t) {
		t.Skip("web/ is built in this checkout — this test only means something when it is not")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := NewMulti(MultiConfig{AllowOpen: true}, nil, logger)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/next/", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Errorf("/next/ with no build present = %d, want 404 with a plain explanation, not a panic", recorder.Code)
	}
}
