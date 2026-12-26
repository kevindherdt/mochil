package web

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// failingWriter is a cache file that cannot take the bytes (a full disk, a read-only cache directory).
type failingWriter struct{ calls int }

func (w *failingWriter) Write(p []byte) (int, error) {
	w.calls++
	return 0, errors.New("no space left on device")
}

// The download is the point and the cache is an optimisation. io.MultiWriter stops at the first writer to
// fail, and the upstream Content-Length has already been sent, so a cache write failure used to end the
// reader's stream early — a truncated book that the client had every reason to think was complete.
func TestCacheSinkKeepsTheDownloadGoingWhenTheCacheFails(t *testing.T) {
	t.Parallel()
	cache := &failingWriter{}
	var download strings.Builder
	sink := &cacheSink{writer: cache}

	written, err := io.Copy(io.MultiWriter(&download, sink), strings.NewReader("the whole book"))
	if err != nil {
		t.Fatalf("the copy failed even though the download writer was healthy: %v", err)
	}
	if written != int64(len("the whole book")) || download.String() != "the whole book" {
		t.Fatalf("download got %q (%d bytes), want the whole book", download.String(), written)
	}
	if !sink.failed {
		t.Fatal("the sink did not record the cache failure, so the caller would commit a partial cache file")
	}
	if cache.calls != 1 {
		t.Fatalf("the cache was written %d times after it started failing; it must be left alone", cache.calls)
	}
}

func TestCacheSinkReportsNoFailureWhenTheCacheKeepsUp(t *testing.T) {
	t.Parallel()
	var cache, download strings.Builder
	sink := &cacheSink{writer: &cache}
	if _, err := io.Copy(io.MultiWriter(&download, sink), strings.NewReader("page one")); err != nil {
		t.Fatal(err)
	}
	if sink.failed {
		t.Fatal("a healthy cache write was reported as a failure")
	}
	if cache.String() != "page one" || download.String() != "page one" {
		t.Fatalf("cache=%q download=%q", cache.String(), download.String())
	}
}
