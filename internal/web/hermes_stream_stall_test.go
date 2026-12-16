package web

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type stallingResponseWriter struct {
	header   http.Header
	released chan struct{}
	once     sync.Once
	mu       sync.Mutex
	deadline time.Time
}

func newStallingResponseWriter() *stallingResponseWriter {
	return &stallingResponseWriter{header: make(http.Header), released: make(chan struct{})}
}

func (w *stallingResponseWriter) Header() http.Header { return w.header }
func (w *stallingResponseWriter) WriteHeader(int)     {}
func (w *stallingResponseWriter) Flush()              {}

func (w *stallingResponseWriter) SetWriteDeadline(deadline time.Time) error {
	w.mu.Lock()
	w.deadline = deadline
	w.mu.Unlock()
	return nil
}

func (w *stallingResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	deadline := w.deadline
	w.mu.Unlock()
	if deadline.IsZero() {
		<-w.released
		return 0, errors.New("released")
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-timer.C:
		return 0, os.ErrDeadlineExceeded
	case <-w.released:
		return 0, errors.New("released")
	}
}

func (w *stallingResponseWriter) release() {
	w.once.Do(func() { close(w.released) })
}

type trackingReadCloser struct {
	reader io.Reader
	closed chan struct{}
	once   sync.Once
}

func (c *trackingReadCloser) Read(p []byte) (int, error) { return c.reader.Read(p) }
func (c *trackingReadCloser) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

// A browser or proxy that stops reading the SSE stream must not block the relay: after the write deadline
// the writer is marked gone, the upstream body is drained and closed, and the handler returns.
func TestHermesStreamStalledClientReleasesWriter(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	writer := newStallingResponseWriter()
	t.Cleanup(writer.release)
	stream := newHermesStreamWriter(writer)
	body := &trackingReadCloser{
		reader: strings.NewReader(strings.Repeat("data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n", 512)),
		closed: make(chan struct{}),
	}
	finished := make(chan struct{})
	go func() {
		pumpHermes(stream, body)
		close(finished)
	}()

	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		writer.release()
		<-finished
		t.Fatal("pumpHermes stayed blocked on a stalled browser write")
	}
	select {
	case <-body.closed:
	default:
		t.Fatal("pumpHermes returned without closing the upstream body")
	}
}
