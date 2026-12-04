package web

import (
	"net/http"
	"time"
)

const (
	// writeStallTimeout is how long one write may block before the connection counts as abandoned. A
	// client that keeps reading pushes it forward, so slow transfers are unaffected.
	writeStallTimeout = 60 * time.Second
	// Refreshing the deadline on every chunk would cost a syscall per 32 KiB. This is often enough to
	// notice a stalled peer and rare enough to not be measurable.
	writeStallRefresh = 5 * time.Second
)

// stallGuard pushes the response's write deadline forward as bytes flow.
//
// The server sets no WriteTimeout, because a global one would cut long downloads short. The cost of that
// choice is that a peer which stops reading while keeping the socket open blocks the handler in Write
// forever: for a collection download that holds one of two global slots, and for a file it holds a
// descriptor and a goroutine. A refreshed per-write deadline fails just the abandoned transfer.
//
// SetWriteDeadline is a no-op over HTTP/2, where the transport has its own flow control, so the guard is
// safe to install everywhere.
type stallGuard struct {
	http.ResponseWriter
	control   *http.ResponseController
	refreshed time.Time
}

func newStallGuard(w http.ResponseWriter) *stallGuard {
	return &stallGuard{ResponseWriter: w, control: http.NewResponseController(w)}
}

func (g *stallGuard) Write(p []byte) (int, error) {
	if now := time.Now(); now.Sub(g.refreshed) >= writeStallRefresh {
		_ = g.control.SetWriteDeadline(now.Add(writeStallTimeout))
		g.refreshed = now
	}
	return g.ResponseWriter.Write(p)
}

func (g *stallGuard) Flush() {
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
