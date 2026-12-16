package web

import (
	"io"
	"net/http"
	"time"
)

var (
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

func (g *stallGuard) arm() {
	if now := time.Now(); now.Sub(g.refreshed) >= writeStallRefresh {
		_ = g.control.SetWriteDeadline(now.Add(writeStallTimeout))
		g.refreshed = now
	}
}

func (g *stallGuard) Write(p []byte) (int, error) {
	g.arm()
	return g.ResponseWriter.Write(p)
}

func (g *stallGuard) Flush() {
	g.arm()
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *stallGuard) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// writeStallChunkBytes keeps each guarded Write small enough that arm() gets a chance to push the
// deadline forward while a slow-but-steady client drains a large body. One Write for a whole
// buffer only arms the deadline once, so a transfer that takes longer than writeStallTimeout but
// keeps making progress would be cut off.
const writeStallChunkBytes = 32 << 10

// writeAllChunked writes b through g in bounded chunks so the write deadline refreshes as bytes
// flow. bytes.Reader.WriteTo must not be used for this: it hands the whole buffer to one Write.
func writeAllChunked(g *stallGuard, b []byte) (int, error) {
	written := 0
	for len(b) > 0 {
		chunk := b
		if len(chunk) > writeStallChunkBytes {
			chunk = chunk[:writeStallChunkBytes]
		}
		n, err := g.Write(chunk)
		written += n
		b = b[n:]
		if err != nil {
			return written, err
		}
		if n < len(chunk) {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}
