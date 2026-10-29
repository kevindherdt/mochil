package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAndroidAppDownloadServesConfiguredAPK(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bobobooks.apk")
	if err := os.WriteFile(path, []byte("signed-apk"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{AndroidAPK: path}, []Library{{ID: "books", Name: "Books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, "/api/android/app.apk", nil))
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/vnd.android.package-archive" || response.Header().Get("X-BoboBooks-App-Version") != androidAppVersion {
			t.Fatalf("%s response=%d headers=%v", method, response.Code, response.Header())
		}
		if method == http.MethodGet && response.Body.String() != "signed-apk" {
			t.Fatalf("download body=%q", response.Body.String())
		}
	}
}

func TestAndroidAppDownloadIsUnavailableWithoutConfiguredFile(t *testing.T) {
	server := &multiServer{}
	response := httptest.NewRecorder()
	server.androidAppDownload(response, httptest.NewRequest(http.MethodGet, "/api/android/app.apk", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status=%d", response.Code)
	}
}

func TestAndroidAppInfo(t *testing.T) {
	server := &multiServer{cfg: MultiConfig{AndroidAPK: "/configured/app.apk"}}
	response := httptest.NewRecorder()
	server.androidAppInfo(response, httptest.NewRequest(http.MethodGet, "/api/android/v1/app", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"version_code":`+strconv.Itoa(androidAppVersionCode)) || !strings.Contains(response.Body.String(), `"download_url":"/api/android/v1/app.apk"`) || !strings.Contains(response.Body.String(), `"release_notes"`) {
		t.Fatalf("response=%d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "intentional seeks") || strings.Contains(response.Body.String(), "redundant encrypted writes") || strings.Contains(response.Body.String(), "progress outboxes") {
		t.Fatalf("release notes contain changes from an older release: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "marked On server") || strings.Contains(response.Body.String(), "new video player layout") || strings.Contains(response.Body.String(), "feed could not be refreshed") || strings.Contains(response.Body.String(), "no longer closes the player") || strings.Contains(response.Body.String(), "icons in the options menu") || strings.Contains(response.Body.String(), "switches to the original file") || strings.Contains(response.Body.String(), "always starts from the beginning") || strings.Contains(response.Body.String(), "Settings tidied") || strings.Contains(response.Body.String(), "no longer drops back to the chapter") || strings.Contains(response.Body.String(), "download as text only") || strings.Contains(response.Body.String(), "only when you press play") || strings.Contains(response.Body.String(), "reach the server when you close a book") || strings.Contains(response.Body.String(), "video player takes remote focus") || strings.Contains(response.Body.String(), "reuse unchanged cached images") || strings.Contains(response.Body.String(), "Sleep timers pause pending playback") {
		t.Fatalf("release notes do not describe only the current release: %s", response.Body.String())
	}
}
