package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

const (
	androidAppVersion     = "0.18.0"
	androidAppVersionCode = 251
)

func (m *multiServer) androidAppInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if m.cfg.AndroidAPK == "" {
		http.Error(w, "The Android app download is not configured", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version_name": androidAppVersion,
		"version_code": androidAppVersionCode,
		"download_url": "/api/android/v1/app.apk",
		"release_notes": map[string][]string{
			"improvements": {
				"Books with their own recorded narration (Storyteller) now play it in the book reader: press play and the recording follows your page, highlights the sentence and keeps going with the screen off.",
				"Opening a book shows how much has arrived, on the shelf and on the dashboard.",
				"Read-along books download as text only (about 1 MB instead of hundreds), and the audio streams as you listen.",
			},
			"fixes": {
				"Opening a read-along book no longer looks like nothing happened.",
			},
		},
	})
}

func (m *multiServer) androidAppDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if m.cfg.AndroidAPK == "" {
		http.Error(w, "The Android app download is not configured", http.StatusNotFound)
		return
	}
	file, err := os.Open(m.cfg.AndroidAPK)
	if err != nil {
		http.Error(w, "The Android app is temporarily unavailable", http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "The Android app is temporarily unavailable", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="bobobooks-android.apk"`)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-BoboBooks-App-Version", androidAppVersion)
	w.Header().Set("ETag", fmt.Sprintf(`W/"%x-%x"`, info.Size(), info.ModTime().Unix()))
	http.ServeContent(w, r, filepath.Base(m.cfg.AndroidAPK), info.ModTime(), file)
}
