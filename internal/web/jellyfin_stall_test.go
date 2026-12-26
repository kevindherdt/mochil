package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
)

// The artwork relay and the subtitle relay must hand a large body to the
// connection in bounded guarded chunks, exactly like the other relays, so a
// slow but steady reader refreshes the write deadline instead of being cut off
// after one arm.
func TestJellyfinSourceArtworkRefreshesTheDeadlineWhileAReaderDrains(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 500*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	body := append([]byte("image-prefix"), bytes.Repeat([]byte("x"), 3*writeStallChunkBytes)...)
	fake.artworkBody = body
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	library := "jellyfin-srv:" + connectionID + ":view-movies"

	writer := &slowSteadyResponseWriter{header: make(http.Header), delay: 15 * time.Millisecond}
	request := httptest.NewRequest(http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1?v=tag", nil)
	handler.ServeHTTP(writer, request)

	if len(writer.chunks) < 2 {
		t.Fatalf("artwork handler wrote %d chunk(s), want a chunked write loop", len(writer.chunks))
	}
	for _, size := range writer.chunks {
		if size > writeStallChunkBytes {
			t.Fatalf("artwork handler wrote a %d-byte chunk, want at most %d", size, writeStallChunkBytes)
		}
	}
	if len(writer.deadlines) < 2 || !writer.deadlines[len(writer.deadlines)-1].After(writer.deadlines[0]) {
		t.Fatalf("write deadline was armed %d time(s) with deadlines %v, want it refreshed as chunks flowed", len(writer.deadlines), writer.deadlines)
	}
	if !bytes.Equal(writer.body.Bytes(), body) {
		t.Fatalf("artwork body = %d bytes, want %d", writer.body.Len(), len(body))
	}
}

func TestJellyfinSourceSubtitleRefreshesTheDeadlineWhileAReaderDrains(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 500*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	fake := newWebPlaybackFake(t)
	body := append([]byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello\n"), bytes.Repeat([]byte("x"), 3*writeStallChunkBytes)...)
	fake.subtitleBody = body
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"

	writer := &slowSteadyResponseWriter{header: make(http.Header), delay: 15 * time.Millisecond}
	request := httptest.NewRequest(http.MethodGet, "/api/video-subtitles/"+url.PathEscape(moviesLibrary)+"/movie-1/2.vtt", nil)
	handler.ServeHTTP(writer, request)

	if len(writer.chunks) < 2 {
		t.Fatalf("subtitle handler wrote %d chunk(s), want a chunked write loop", len(writer.chunks))
	}
	for _, size := range writer.chunks {
		if size > writeStallChunkBytes {
			t.Fatalf("subtitle handler wrote a %d-byte chunk, want at most %d", size, writeStallChunkBytes)
		}
	}
	if len(writer.deadlines) < 2 || !writer.deadlines[len(writer.deadlines)-1].After(writer.deadlines[0]) {
		t.Fatalf("write deadline was armed %d time(s) with deadlines %v, want it refreshed as chunks flowed", len(writer.deadlines), writer.deadlines)
	}
	if !bytes.Equal(writer.body.Bytes(), body) {
		t.Fatalf("subtitle body = %d bytes, want %d", writer.body.Len(), len(body))
	}
}
