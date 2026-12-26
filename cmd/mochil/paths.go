package main

import (
	"os"
	"path/filepath"
	"strings"
)

// browseRoots are the locations administrators may browse when choosing a
// library folder. MOCHIL_BROWSE_ROOTS (comma separated) overrides the
// conventional media mounts.
func browseRoots() []string {
	configured := env("MOCHIL_BROWSE_ROOTS", "/media,/books")
	roots := make([]string, 0, 4)
	for _, root := range strings.Split(configured, ",") {
		if root = strings.TrimSpace(root); root != "" {
			roots = append(roots, root)
		}
	}
	return roots
}

// androidAPKPath answers where the installable app lives. MOCHIL_ANDROID_APK wins; otherwise a build
// dropped into the data directory under this name is served. A self-hosted server that hosts the app
// then needs nothing but the file, and one that does not still answers "not configured" instead of
// pretending an update exists.
func androidAPKPath(dataDir string) string {
	if configured := env("MOCHIL_ANDROID_APK", ""); configured != "" {
		return configured
	}
	// The data volume comes first because that is the one worth backing up, but a container's cache
	// directory lives under /config, so both are tried: an install that drops the build in either
	// place should not need to know which one the server happens to call its data directory.
	for _, candidate := range []string{
		filepath.Join(dataDir, "mochil-android.apk"),
		filepath.Join(env("MOCHIL_DATA_DIR", "/data"), "mochil-android.apk"),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
