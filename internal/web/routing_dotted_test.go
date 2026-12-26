package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func dottedRouteServer(t *testing.T) http.Handler {
	t.Helper()
	handler, err := NewMulti(MultiConfig{AllowOpen: true}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

// A playlist named "Vol. 2" is `/playlists/Vol.%202`. In-app navigation always worked; a reload, a
// bookmark or a shared link did not, because the default branch treated any dotted path as a missing file
// and answered the branded 404 instead of the app — which then routed it.
func TestADottedAppRouteSurvivesAReload(t *testing.T) {
	t.Parallel()
	if !nextAppBuilt(t) {
		// CI runs this suite without building the frontend, and there is no shell to answer with. The rule under
		// test is the routing decision, which needs the shell present to be observable at all.
		t.Skip("internal/web/static/next/ not built — run `npm run build` in web/ first")
	}
	handler := dottedRouteServer(t)
	request := httptest.NewRequest(http.MethodGet, "/playlists/Vol.%202", nil)
	request.Header.Set("Sec-Fetch-Dest", "document")
	request.Header.Set("Accept", "text/html,application/xhtml+xml")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("/playlists/Vol.%%202 = %d, want the app shell", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "<div id=\"root\"") && !strings.Contains(recorder.Body.String(), `<div id=root`) {
		t.Fatalf("the response is not the app shell: %.200s", recorder.Body.String())
	}
}

// The other half of the same rule: a request for a file that is not there must not be answered with the
// shell. A script asking for a missing bundle has to get a 404, or the failure moves to a parse error.
func TestAMissingAssetStillGetsTheBranded404(t *testing.T) {
	t.Parallel()
	handler := dottedRouteServer(t)
	request := httptest.NewRequest(http.MethodGet, "/assets/next/assets/missing-abc123.js", nil)
	request.Header.Set("Sec-Fetch-Dest", "script")
	request.Header.Set("Accept", "*/*")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("a missing script = %d, want 404", recorder.Code)
	}
}

// The built shell links to /favicon.svg and /icons.svg, both of which ship in static/next — and both used
// to 404 through the same extension rule. They also must not be cached as immutable, since their names do
// not change between deploys.
func TestBuiltRootFilesAreServedAndRevalidated(t *testing.T) {
	t.Parallel()
	handler := dottedRouteServer(t)
	for _, name := range []string{"/favicon.svg", "/icons.svg"} {
		if !fileExistsInFS(staticFiles, "static/next"+name) {
			continue // not every build emits both; the assertion below is about the ones that do
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, name, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s = %d, want 200", name, recorder.Code)
		}
		if cache := recorder.Header().Get("Cache-Control"); strings.Contains(cache, "immutable") {
			t.Fatalf("%s carries an immutable year-long cache, so a changed icon would never reach a device: %q", name, cache)
		}
	}
}

// The validator has to be a valid ETag and it has to be honoured: this served the whole file again on
// every revalidation.
func TestNextAssetSendsAValidETagAndAnswers304(t *testing.T) {
	t.Parallel()
	handler := dottedRouteServer(t)
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Skip("this build has no favicon.svg to ask about")
	}
	if strings.ContainsAny(etag, "\\") || !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("ETag %q is not a valid strong validator (Go %%q on raw bytes leaks backslash escapes)", etag)
	}
	second := httptest.NewRequest(http.MethodGet, "/favicon.svg", nil)
	second.Header.Set("If-None-Match", etag)
	revalidated := httptest.NewRecorder()
	handler.ServeHTTP(revalidated, second)
	if revalidated.Code != http.StatusNotModified {
		t.Fatalf("revalidation = %d, want 304", revalidated.Code)
	}
	if revalidated.Body.Len() != 0 {
		t.Fatalf("a 304 carried %d bytes of body", revalidated.Body.Len())
	}
}
