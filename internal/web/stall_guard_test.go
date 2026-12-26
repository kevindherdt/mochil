package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/narration"
)

type slowSteadyResponseWriter struct {
	header    http.Header
	mu        sync.Mutex
	deadline  time.Time
	deadlines []time.Time
	chunks    []int
	body      bytes.Buffer
	delay     time.Duration
}

func (w *slowSteadyResponseWriter) Header() http.Header { return w.header }
func (w *slowSteadyResponseWriter) WriteHeader(int)     {}
func (w *slowSteadyResponseWriter) Flush()              {}

func (w *slowSteadyResponseWriter) SetWriteDeadline(deadline time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.deadline = deadline
	w.deadlines = append(w.deadlines, deadline)
	return nil
}

func (w *slowSteadyResponseWriter) Write(p []byte) (int, error) {
	// The slow reader itself is the thing under test: Write blocks for delay so the
	// write-deadline refresh path is exercised, and the test checks the chunks and
	// deadlines it saw. Do not turn this into a condition wait.
	time.Sleep(w.delay)
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.deadline.IsZero() && !time.Now().Before(w.deadline) {
		return 0, os.ErrDeadlineExceeded
	}
	w.chunks = append(w.chunks, len(p))
	return w.body.Write(p)
}

// narrationSpeak must hand a large WAV to the connection in bounded guarded chunks, so a slow but
// steady reader pushes the write deadline forward instead of being cut off after one arm.
func TestNarrationSpeakRefreshesTheDeadlineWhileAReaderDrains(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 500*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntimeOf(t, 256<<10)})
	t.Cleanup(m.narration.Close)

	writer := &slowSteadyResponseWriter{header: make(http.Header), delay: 15 * time.Millisecond}
	request := httptest.NewRequest(http.MethodPost, "/api/narration/speak", strings.NewReader(`{"text":"The lantern swung.","voice":"cosette"}`))
	m.narrationSpeak(writer, request)

	if len(writer.chunks) < 2 {
		t.Fatalf("narrationSpeak wrote %d chunk(s), want a chunked write loop", len(writer.chunks))
	}
	for _, size := range writer.chunks {
		if size > writeStallChunkBytes {
			t.Fatalf("narrationSpeak wrote a %d-byte chunk, want at most %d", size, writeStallChunkBytes)
		}
	}
	if len(writer.deadlines) < 2 || !writer.deadlines[len(writer.deadlines)-1].After(writer.deadlines[0]) {
		t.Fatalf("write deadline was armed %d time(s) with deadlines %v, want it refreshed as chunks flowed", len(writer.deadlines), writer.deadlines)
	}
	if !bytes.HasPrefix(writer.body.Bytes(), []byte("RIFF")) || writer.body.Len() < 256<<10 {
		t.Fatalf("narrationSpeak body = %d bytes, want the full WAV", writer.body.Len())
	}
}
