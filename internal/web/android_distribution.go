package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

const (
	androidAppVersion     = "0.17.0"
	androidAppVersionCode = 249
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
				"Read aloud in the book reader: a voice reads the book from your page, keeps going with the screen off, and shows the sentence it is on.",
				"Choose the voice and speed, and set a sleep timer (minutes, or the end of the chapter). Needs the narration module on the server.",
				"Android TV and the music, video and comic players are unchanged.",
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
