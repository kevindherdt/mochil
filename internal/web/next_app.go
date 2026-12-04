package web

// next_app.go serves the React/TypeScript app — the default since cutover. It is deliberately separate from
// static_http.go's legacy serveStatic: that function carries a lot of legacy-only behaviour
// (bundle-fallback-on-hash-miss, sw.js shell renaming, ?v= cache busting) that does not apply here, because the new
// app's assets are content-hashed by Vite and need none of it.

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// nextApp serves the SPA from the root. A request for a real built file (an asset under /assets/… or index.html)
// is served as-is; anything else is an app route, so index.html goes back and the client-side router takes over.
func (m *multiServer) nextApp(w http.ResponseWriter, r *http.Request) {
	clean := path.Clean(r.URL.Path)
	name := "static/next" + strings.TrimSuffix(clean, "/")
	if clean == "/" {
		name = "static/next/index.html"
	}
	if strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}

	if _, err := staticFiles.ReadFile(name); err != nil {
		if !fileExistsInFS(staticFiles, "static/next/index.html") {
			// web/ hasn't been built into this image at all (no Node build stage yet, or a dev
			// checkout) — say so plainly rather than serving a 404 that looks like a typo'd URL.
			http.Error(w, "The new app (web/) is not built into this image yet.", http.StatusNotFound)
			return
		}
		m.serveNextFile(w, r, "static/next/index.html")
		return
	}
	m.serveNextFile(w, r, name)
}

func (m *multiServer) serveNextFile(w http.ResponseWriter, r *http.Request, name string) {
	value, ok := staticAssetCache.Load(name)
	if !ok {
		b, err := staticFiles.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		sum := sha256.Sum256(b)
		value, _ = staticAssetCache.LoadOrStore(name, staticAsset{
			data:        b,
			contentType: mime.TypeByExtension(path.Ext(name)),
			// %x, not %q: %q formats a []byte as a Go-quoted string, so the validator came out with
			// backslash escapes and non-ASCII runes in it ("\xcĉc\xf6…") and a 0x22 byte would have put
			// an escaped quote inside the tag. Every other ETag in the app is hex.
			etag: fmt.Sprintf(`"%x"`, sum[:12]),
		})
	}
	asset := value.(staticAsset)
	if asset.contentType != "" {
		w.Header().Set("Content-Type", asset.contentType)
	}
	w.Header().Set("ETag", asset.etag)
	// Revalidating must cost a 304, not a second body: this answered 200 with the whole file every time.
	if r.Header.Get("If-None-Match") == asset.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if name == "static/next/index.html" {
		// The app carries one inline script — the fragment-to-path rewrite that keeps an old "#/library"
		// bookmark working — so index.html goes through the same policy builder as every other page the server
		// answers, with its hash computed from the bytes actually served. Without this the SPA was the only page
		// in the app with no policy at all, which is backwards: it is the page every session loads.
		//
		// Assets under assets/ are JS, CSS and fonts, never a document, so they carry no policy. index.html is
		// the only file here whose name never changes, so it also must never be cached.
		w.Header().Set("Content-Security-Policy", documentPolicy(inlineScriptHashes(string(asset.data)), policyOptions{}))
		w.Header().Set("Cache-Control", "no-store")
	} else if strings.HasPrefix(name, "static/next/assets/") {
		// Files under assets/ are named by Vite with a content hash; the name changes when the content
		// does, so it is safe to cache forever. Anything else in static/next (favicon.svg, icons.svg)
		// keeps its name across deploys, so a year would freeze an old icon on every device.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(asset.data)
}

func fileExistsInFS(f fs.FS, name string) bool {
	_, err := fs.Stat(f, name)
	return err == nil
}
