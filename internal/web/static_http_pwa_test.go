package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstallableAppFilesAreServedFromTheRoot(t *testing.T) {
	t.Parallel()
	m := &multiServer{}
	worker := httptest.NewRecorder()
	m.pwaFile(worker, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	if worker.Code != http.StatusOK || worker.Header().Get("Service-Worker-Allowed") != "/" || !strings.Contains(worker.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("service worker: %d %v", worker.Code, worker.Header())
	}
	if cache := worker.Header().Get("Cache-Control"); !strings.Contains(cache, "no-cache") {
		t.Fatalf("the worker must revalidate on every load, got %q", cache)
	}
	manifest := httptest.NewRecorder()
	m.pwaFile(manifest, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))
	if manifest.Code != http.StatusOK || manifest.Header().Get("Content-Type") != "application/manifest+json" || !strings.Contains(manifest.Body.String(), `"display": "standalone"`) {
		t.Fatalf("manifest: %d %v", manifest.Code, manifest.Header())
	}
	// The name is what an installed home-screen icon is labelled with, and nothing else in the app renders it, so a
	// rename that misses this file is invisible until someone installs the app. It said BoboBooks for weeks.
	for _, field := range []string{`"name": "Mochil"`, `"short_name": "Mochil"`} {
		if !strings.Contains(manifest.Body.String(), field) {
			t.Fatalf("manifest must carry %s so the installed app is not labelled with the old product name", field)
		}
	}
	for _, stale := range []string{"BoboBooks"} {
		if strings.Contains(manifest.Body.String(), stale) {
			t.Fatalf("manifest still names the retired product %q", stale)
		}
	}
	for _, icon := range []string{"icon-48.png", "icon-128.png", "icon-256.png", "icon-192.png", "icon-512.png", "icon-maskable-512.png", "apple-touch-icon.png", "favicon-32.png"} {
		response := httptest.NewRecorder()
		m.assets(response, httptest.NewRequest(http.MethodGet, "/assets/icons/"+icon, nil))
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("%s: %d %v", icon, response.Code, response.Header())
		}
	}
}

func TestReadiumPreviewPageGetsOnlyTheScriptAndBaseRelaxations(t *testing.T) {
	t.Parallel()
	m := &multiServer{}
	for _, target := range []string{"/reader/books/abc", "/reader/books/abc?engine=classic", "/reader/books/abc?engine=readium"} {
		page := httptest.NewRecorder()
		m.reader(page, httptest.NewRequest(http.MethodGet, target, nil))
		policy := page.Header().Get("Content-Security-Policy")
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="readium-host"`) {
			t.Fatalf("%s must serve the Readium reader page: %d", target, page.Code)
		}
		if !strings.Contains(policy, "script-src 'self' blob:;") || !strings.Contains(policy, "base-uri 'self'") {
			t.Fatalf("%s policy %q", target, policy)
		}
		if strings.Contains(policy, "unsafe-eval") || !strings.Contains(policy, "connect-src 'self';") {
			t.Fatalf("%s loosened beyond the Readium reader: %q", target, policy)
		}
	}
}
