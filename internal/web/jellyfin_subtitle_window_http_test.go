package web

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

func embeddedSubtitleSourceFixture() []any {
	text := true
	return []any{
		map[string]any{
			"Id": "ms-movie-first",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "IsDefault": true},
				map[string]any{
					"Index": 2, "Type": "Subtitle", "Codec": "ass", "Language": "eng",
					"IsTextSubtitleStream": &text, "DeliveryMethod": "Embed", "SupportsExternalStream": false,
				},
			},
		},
	}
}

type webWindowExtractor struct {
	mu        sync.Mutex
	wholeHits int
	windows   []windowRange
	run       func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error)
}

type windowRange struct {
	start time.Duration
	end   time.Duration
}

func (e *webWindowExtractor) Extract(context.Context, string, int) ([]byte, error) {
	e.mu.Lock()
	e.wholeHits++
	e.mu.Unlock()
	return nil, errors.New("whole extraction must not run for a window request")
}

func (e *webWindowExtractor) ExtractWindow(ctx context.Context, _ string, _ int, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
	e.mu.Lock()
	e.windows = append(e.windows, windowRange{start: start, end: end})
	run := e.run
	e.mu.Unlock()
	if run == nil {
		data := []byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nwindow line\n")
		_ = emit(data)
		return data, nil
	}
	return run(ctx, start, end, emit)
}

func (e *webWindowExtractor) snapshot() (int, []windowRange) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.wholeHits, append([]windowRange(nil), e.windows...)
}

func TestJellyfinSubtitleWindowStreamsAndValidates(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = embeddedSubtitleSourceFixture()
	first := []byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst line\n\n")
	second := []byte("00:01:02.000 --> 00:01:03.000\nsecond line\n")
	release := make(chan struct{})
	extractor := &webWindowExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			if start != 60*time.Second || end != 120*time.Second {
				t.Errorf("window = %s..%s, want 60..120", start, end)
			}
			if err := emit(first); err != nil {
				return nil, err
			}
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if err := emit(second); err != nil {
				return nil, err
			}
			return append(append([]byte(nil), first...), second...), nil
		},
	}
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{SubtitleExtractor: extractor})
	server := httptest.NewServer(handler)
	defer server.Close()
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	basePath := "/api/video-subtitles/" + url.PathEscape(moviesLibrary) + "/movie-1/2.vtt"

	// Invalid windows are rejected before any extraction starts.
	for _, query := range []string{"window_start=0&window_end=120", "window_start=abc&window_end=120", "window_start=60", "window_start=30&window_end=90"} {
		response, err := http.Get(server.URL + basePath + "?" + query)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid window %q = %d %s, want 400", query, response.StatusCode, body)
		}
	}
	if whole, windows := extractor.snapshot(); whole != 0 || len(windows) != 0 {
		t.Fatalf("invalid windows ran extraction: whole=%d windows=%d", whole, len(windows))
	}

	response, err := http.Get(server.URL + basePath + "?window_start=60&window_end=120")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("window subtitle status = %d", response.StatusCode)
	}
	if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/vtt") {
		t.Fatalf("content type = %q", contentType)
	}
	reader := bufio.NewReader(response.Body)
	firstLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("reading first streamed line: %v", err)
	}
	firstCueLine := firstLine
	if !strings.Contains(firstLine, "WEBVTT") {
		t.Fatalf("first streamed line = %q", firstLine)
	}
	// The first cue line must arrive while the extraction is still blocked on release.
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("reading first cue: %v", readErr)
		}
		if strings.Contains(line, "first line") {
			firstCueLine = line
			break
		}
	}
	if !strings.Contains(firstCueLine, "first line") {
		t.Fatalf("first cue = %q", firstCueLine)
	}
	select {
	case <-release:
	default:
		// Still blocked: the header and first line arrived before the window finished.
		close(release)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("reading rest: %v", err)
	}
	if !strings.Contains(string(rest), "second line") {
		t.Fatalf("streamed rest = %q", rest)
	}
	if whole, windows := extractor.snapshot(); whole != 0 || len(windows) != 1 {
		t.Fatalf("extractor calls whole=%d windows=%#v", whole, windows)
	}
	// Once a client drains the window body to the end, the finished window is cached for another request.
	cachedResponse, err := http.Get(server.URL + basePath + "?window_start=61&window_end=119")
	if err != nil {
		t.Fatal(err)
	}
	cachedBody, _ := io.ReadAll(cachedResponse.Body)
	cachedResponse.Body.Close()
	if cachedResponse.StatusCode != http.StatusOK {
		t.Fatalf("cached window status = %d %s", cachedResponse.StatusCode, cachedBody)
	}
	if !strings.Contains(string(cachedBody), "first line") || !strings.Contains(string(cachedBody), "second line") {
		t.Fatalf("cached window body = %q", cachedBody)
	}
	if whole, windows := extractor.snapshot(); whole != 0 || len(windows) != 1 {
		t.Fatalf("drained window was not cached: whole=%d windows=%#v", whole, windows)
	}
}

func TestJellyfinSubtitleWindowErrorHasNoCacheHeader(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = embeddedSubtitleSourceFixture()
	failing := &webWindowExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			return nil, errors.New("extractor failed before writing anything")
		},
	}
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{SubtitleExtractor: failing})
	server := httptest.NewServer(handler)
	defer server.Close()
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	basePath := "/api/video-subtitles/" + url.PathEscape(moviesLibrary) + "/movie-1/"

	cases := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{"extractor failure", basePath + "2.vtt?window_start=60&window_end=120", http.StatusBadGateway},
		{"missing track", basePath + "7.vtt?window_start=60&window_end=120", http.StatusNotFound},
	}
	for _, tc := range cases {
		response, err := http.Get(server.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != tc.wantStatus {
			t.Fatalf("%s status = %d %s, want %d", tc.name, response.StatusCode, body, tc.wantStatus)
		}
		if cacheControl := response.Header.Get("Cache-Control"); strings.Contains(strings.ToLower(cacheControl), "max-age") {
			t.Fatalf("%s error Cache-Control = %q, want no max-age (a retry must reach the server)", tc.name, cacheControl)
		}
		if contentType := response.Header.Get("Content-Type"); strings.HasPrefix(contentType, "text/vtt") {
			t.Fatalf("%s error Content-Type = %q, want not a subtitle success type", tc.name, contentType)
		}
	}
}

func TestJellyfinSubtitleWindowClientCancelStopsExtraction(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = embeddedSubtitleSourceFixture()
	started := make(chan struct{})
	cancelled := make(chan struct{}, 1)
	var startedOnce sync.Once
	extractor := &webWindowExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			_ = emit([]byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst line\n\n"))
			startedOnce.Do(func() { close(started) })
			select {
			case <-ctx.Done():
				cancelled <- struct{}{}
				return nil, ctx.Err()
			case <-time.After(10 * time.Second):
				return nil, errors.New("extraction was never cancelled")
			}
		},
	}
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{SubtitleExtractor: extractor})
	server := httptest.NewServer(handler)
	defer server.Close()
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	basePath := "/api/video-subtitles/" + url.PathEscape(moviesLibrary) + "/movie-1/2.vtt"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+basePath+"?window_start=60&window_end=120", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("window extraction never started")
	}
	cancel()
	_ = response.Body.Close()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelling the client did not stop window extraction")
	}
}

func TestJellyfinSubtitleWithoutWindowKeepsWholeExtraction(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = embeddedSubtitleSourceFixture()
	extractor := &webWindowExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			t.Error("windowed extraction ran without a window")
			return nil, errors.New("window extraction must not run")
		},
	}
	whole := &webWholeSubtitleExtractor{}
	combined := &webCombinedSubtitleExtractor{whole: whole, window: extractor}
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{SubtitleExtractor: combined})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	response := webPlaybackDo(handler, http.MethodGet,
		"/api/video-subtitles/"+url.PathEscape(moviesLibrary)+"/movie-1/2.vtt", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("no-window subtitle = %d %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "whole subtitle") {
		t.Fatalf("no-window body = %q", response.Body.String())
	}
	if whole.calls() != 1 {
		t.Fatalf("whole extractor calls = %d, want 1", whole.calls())
	}
	if _, windows := extractor.snapshot(); len(windows) != 0 {
		t.Fatalf("window extractor ran without window: %#v", windows)
	}
}

type webWholeSubtitleExtractor struct {
	mu     sync.Mutex
	callsN int
}

func (w *webWholeSubtitleExtractor) Extract(context.Context, string, int) ([]byte, error) {
	w.mu.Lock()
	w.callsN++
	w.mu.Unlock()
	return []byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nwhole subtitle\n"), nil
}

func (w *webWholeSubtitleExtractor) calls() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.callsN
}

type webCombinedSubtitleExtractor struct {
	whole  video.RemoteSubtitleExtractor
	window video.RemoteSubtitleWindowExtractor
}

func (c *webCombinedSubtitleExtractor) Extract(ctx context.Context, url string, index int) ([]byte, error) {
	return c.whole.Extract(ctx, url, index)
}

func (c *webCombinedSubtitleExtractor) ExtractWindow(ctx context.Context, url string, index int, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
	return c.window.ExtractWindow(ctx, url, index, start, end, emit)
}
