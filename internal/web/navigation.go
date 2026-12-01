package web

import (
	"net/http"
	"strings"
)

// navigationRequest reports whether the browser is asking for a page rather than for a file. The default
// branch uses it to tell an app route that happens to contain a dot ("/playlists/Vol. 2") from a request
// for a missing asset: a navigation must reach the app router and show its own Not-found screen, while a
// script or image asking for a path that is not there still gets the branded 404.
//
// Two signals, because neither is universal: `Sec-Fetch-Dest` is sent by every current browser and says
// exactly what the request is for, and `Accept: text/html` covers clients that predate it. A fetch()
// for JSON sends Accept: */* and is correctly not a navigation.
func navigationRequest(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "document", "iframe", "frame", "empty":
		// "empty" is how a browser labels a typed address or a bookmarked navigation when it has no
		// better hint; treat it as a page rather than 404ing a real route.
		return true
	}
	if r.Header.Get("Sec-Fetch-Dest") != "" {
		return false
	}
	accept := r.Header.Get("Accept")
	// No */* case on purpose: curl and every JSON client send that, and a typo'd asset should still 404
	// rather than be answered with an HTML shell (that is the bug this branch exists for in reverse).
	return strings.Contains(accept, "text/html")
}
