package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The shell cache must be named after the build, or an upgrade keeps serving the index.html (and the
// script it points at) from the previous release.
func TestServiceWorkerNamesItsShellAfterTheBuild(t *testing.T) {
	server := &multiServer{}
	recorder := httptest.NewRecorder()
	server.serveStatic(recorder, httptest.NewRequest(http.MethodGet, "/sw.js", nil), "static/sw.js")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	body := recorder.Body.String()
	if strings.Contains(body, "__BUILD__") {
		t.Fatal("the placeholder was served unstamped")
	}
	if !strings.Contains(body, `const SHELL = "mochil-shell-`) {
		t.Fatalf("no versioned shell cache in:\n%s", body[:200])
	}
}
