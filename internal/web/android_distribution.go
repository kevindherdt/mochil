package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

const (
	androidAppVersion     = "0.18.12"
	androidAppVersionCode = 263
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
				"A new video player layout on phones: large play button, rewind and forward at the edges, a thicker seek bar, and Subtitles and Audio tracks along the bottom.",
				"Choosing an audio track or subtitles in the video player no longer closes the player or crashes the app.",
				"If the new player layout cannot load, the player says why and no longer draws its extra row over the stock controls.",
				"The video title follows the episode, and the options button matches the back arrow.",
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
