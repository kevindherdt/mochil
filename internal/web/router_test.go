package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Import is a basic need (bringing files into a library), not the optional spreadsheet editor
// that shares the /editor URL prefix. It must stay reachable even when a fresh install has never
// turned the editor module on, or nothing links to it and nobody finds it.
// It lives in the app at /import now, and the old /legacy/editor/import address forwards there, so both have to
// keep working without the editor module — a redirect is the reachable answer for the old one.
func TestEditorImportPageIsReachableWithoutTheEditorModule(t *testing.T) {
	t.Parallel()
	handler, err := NewMulti(MultiConfig{AllowOpen: true, Modules: map[string]bool{"editor": false}}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	// Import lives in the app at /import now, so reachability is the app's answer, not a page of its own. That route
	// needs the built bundle, which CI does not have — skip rather than assert a build-dependent status, the same way
	// the other /next tests do.
	if !fileExistsInFS(staticFiles, "static/next/index.html") {
		t.Skip("internal/web/static/next/ not built — run `npm run build` in web/ first")
	}
	imp := httptest.NewRecorder()
	handler.ServeHTTP(imp, httptest.NewRequest(http.MethodGet, "/import", nil))
	if imp.Code == http.StatusNotFound || imp.Code == http.StatusForbidden {
		t.Fatalf("/import = %d, want it reachable while the editor module is off", imp.Code)
	}
	// The retired address stays reachable too, by forwarding instead of 404ing.
	old := httptest.NewRecorder()
	handler.ServeHTTP(old, httptest.NewRequest(http.MethodGet, "/legacy/editor/import", nil))
	if old.Code != http.StatusTemporaryRedirect && old.Code != http.StatusPermanentRedirect {
		t.Fatalf("/legacy/editor/import = %d, want a redirect to /import", old.Code)
	}
	if loc := old.Header().Get("Location"); loc != "/import" {
		t.Fatalf("/legacy/editor/import → %q, want /import", loc)
	}
}

// The Import page is useless if the API it calls is still behind the same gate its
// HTML page was freed from — that half-fix is exactly what shipped once already.
func TestEditorImportAPIsAreReachableWithoutTheEditorModule(t *testing.T) {
	t.Parallel()
	handler, err := NewMulti(MultiConfig{AllowOpen: true, Modules: map[string]bool{}}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"import", "import-names", "import-library"} {
		method := http.MethodGet
		if route != "import" {
			method = http.MethodPost
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/metadata/editor/"+route, strings.NewReader("{}")))
		if rec.Code == http.StatusNotFound {
			t.Fatalf("/api/metadata/editor/%s = 404 while the editor module is off, want it reachable", route)
		}
	}
	// A spreadsheet-only route stays gated.
	spreadsheet := httptest.NewRecorder()
	handler.ServeHTTP(spreadsheet, httptest.NewRequest(http.MethodGet, "/api/metadata/editor/books", nil))
	if spreadsheet.Code != http.StatusNotFound {
		t.Fatalf("/api/metadata/editor/books = %d, want 404 while the editor module is off", spreadsheet.Code)
	}
}
