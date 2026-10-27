package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

const (
	androidAppVersion     = "0.18.1"
	androidAppVersionCode = 252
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
				"Books that carry their own recording are marked with a headphones badge on the shelf.",
				"Read-along starts from the sentence at the top of the page you are on, and carries on from the page you turned to if you paused.",
				"The page only moves when the sentence being read is off screen, and no longer drops back to the chapter's first page.",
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
