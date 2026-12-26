package jellyfinsource

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/video"
)

type fakeWindowSubtitleExtractor struct {
	mu         sync.Mutex
	wholeHits  int
	windowHits []windowCallRecord
	run        func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error)
}

type windowCallRecord struct {
	url   string
	index int
	start time.Duration
	end   time.Duration
}

func (f *fakeWindowSubtitleExtractor) Extract(context.Context, string, int) ([]byte, error) {
	f.mu.Lock()
	f.wholeHits++
	f.mu.Unlock()
	return nil, errors.New("whole-file extraction must not run for a window request")
}

func (f *fakeWindowSubtitleExtractor) ExtractWindow(ctx context.Context, sourceURL string, streamIndex int, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
	f.mu.Lock()
	f.windowHits = append(f.windowHits, windowCallRecord{url: sourceURL, index: streamIndex, start: start, end: end})
	run := f.run
	f.mu.Unlock()
	if run == nil {
		data := []byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nwindow line\n")
		if err := emit(data); err != nil {
			return nil, err
		}
		return data, nil
	}
	return run(ctx, start, end, emit)
}

func (f *fakeWindowSubtitleExtractor) snapshot() (int, []windowCallRecord) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wholeHits, append([]windowCallRecord(nil), f.windowHits...)
}

func streamWindow(t *testing.T, service *Service, libraryID string, index int, start, end int) ([]byte, []string, error) {
	t.Helper()
	var chunks []string
	err := service.StreamSubtitleForSource(context.Background(), "acct", libraryID, "movie-1", "", index,
		&SubtitleWindow{Start: start, End: end}, func(data []byte) error {
			chunks = append(chunks, string(data))
			return nil
		})
	var combined strings.Builder
	for _, chunk := range chunks {
		combined.WriteString(chunk)
	}
	return []byte(combined.String()), chunks, err
}

func TestParseSubtitleWindowValidation(t *testing.T) {
	if window, err := ParseSubtitleWindow("", ""); err != nil || window != nil {
		t.Fatalf("empty window = %#v, %v", window, err)
	}
	window, err := ParseSubtitleWindow("60", "120")
	if err != nil || window == nil || window.Start != 60 || window.End != 120 {
		t.Fatalf("aligned window = %#v, %v", window, err)
	}
	window, err = ParseSubtitleWindow("61", "119")
	if err != nil || window == nil || window.Start != 60 || window.End != 120 {
		t.Fatalf("sub-range in one bucket = %#v, %v", window, err)
	}
	for _, invalid := range [][2]string{
		{"", "60"},
		{"60", ""},
		{"-1", "60"},
		{"60", "60"},
		{"120", "60"},
		{"0", "61"},
		{"0", "120"},
		{"30", "90"},
		{"abc", "120"},
		{"60", "abc"},
		{"60.5", "120"},
	} {
		if window, err := ParseSubtitleWindow(invalid[0], invalid[1]); !errors.Is(err, ErrInvalidSubtitleWindow) {
			t.Fatalf("ParseSubtitleWindow(%q, %q) = %#v, %v, want ErrInvalidSubtitleWindow", invalid[0], invalid[1], window, err)
		}
	}
}

func TestSubtitleWindowStreamsBeforeFinishAndCachesAcrossCalls(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = []byte("0123456789")
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	first := []byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst line\n\n")
	second := []byte("00:01:02.000 --> 00:01:03.000\nsecond line\n")
	release := make(chan struct{})
	firstEmitted := make(chan struct{})
	var once sync.Once
	extractor := &fakeWindowSubtitleExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			if err := emit(first); err != nil {
				return nil, err
			}
			once.Do(func() { close(firstEmitted) })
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
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	type result struct {
		data   []byte
		chunks []string
		err    error
	}
	done := make(chan result, 1)
	go func() {
		data, chunks, err := streamWindow(t, service, libraryID, 3, 60, 120)
		done <- result{data: data, chunks: chunks, err: err}
	}()
	select {
	case <-firstEmitted:
	case <-time.After(3 * time.Second):
		t.Fatal("first window chunk never emitted")
	}
	select {
	case got := <-done:
		t.Fatalf("StreamSubtitleForSource returned before the window finished: %#v", got)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	var doneResult result
	select {
	case doneResult = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not finish")
	}
	if doneResult.err != nil {
		t.Fatalf("stream error: %v", doneResult.err)
	}
	if len(doneResult.chunks) < 2 {
		t.Fatalf("chunks = %#v, want the first line before the window finished", doneResult.chunks)
	}
	if string(doneResult.data) != string(append(append([]byte(nil), first...), second...)) {
		t.Fatalf("streamed data = %q", doneResult.data)
	}
	if whole, _ := extractor.snapshot(); whole != 0 {
		t.Fatalf("whole-file Extract calls = %d, want 0", whole)
	}

	// The finished window is cached; a sub-range in the same aligned window shares it.
	again, chunks, err := streamWindow(t, service, libraryID, 3, 61, 119)
	if err != nil {
		t.Fatalf("cached window: %v", err)
	}
	if len(chunks) != 1 || string(again) != string(doneResult.data) {
		t.Fatalf("cached stream = %q chunks=%d", again, len(chunks))
	}
	_, calls := extractor.snapshot()
	if len(calls) != 1 {
		t.Fatalf("window extractor calls = %d, want 1", len(calls))
	}
	if calls[0].start != 60*time.Second || calls[0].end != 120*time.Second {
		t.Fatalf("first window = %s..%s, want 60..120", calls[0].start, calls[0].end)
	}
	entries, _ := service.subtitleExtractionCacheSize()
	if entries != 1 {
		t.Fatalf("cache entries = %d, want 1", entries)
	}

	// Another window is a separate extraction and reports its own range.
	if _, _, err := streamWindow(t, service, libraryID, 3, 120, 180); err != nil {
		t.Fatalf("second window: %v", err)
	}
	_, calls = extractor.snapshot()
	if len(calls) != 2 || calls[1].start != 120*time.Second || calls[1].end != 180*time.Second {
		t.Fatalf("window extractor calls = %#v", calls)
	}
}

func TestSubtitleWindowCutShortIsNotCachedAndCancelsExtraction(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = []byte("0123456789")
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	started := make(chan struct{})
	var startedOnce sync.Once
	cancelled := make(chan struct{}, 1)
	blocked := true
	extractor := &fakeWindowSubtitleExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			startedOnce.Do(func() { close(started) })
			_ = emit([]byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst line\n\n"))
			if blocked {
				<-ctx.Done()
				cancelled <- struct{}{}
				return nil, ctx.Err()
			}
			return []byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst line\n\n00:01:02.000 --> 00:01:03.000\nsecond line\n"), nil
		},
	}
	cacheDir := t.TempDir()
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
		SubtitleExtractor:      extractor,
		SubtitleCacheDirectory: cacheDir,
	})

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- service.StreamSubtitleForSource(ctx, "acct", libraryID, "movie-1", "", 3,
			&SubtitleWindow{Start: 60, End: 120}, func([]byte) error { return nil })
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("window extraction never started")
	}
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("cancelled window stream returned no error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled stream did not return")
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelling the only waiter did not cancel the extractor")
	}
	if entries, _ := service.subtitleExtractionCacheSize(); entries != 0 {
		t.Fatalf("cut-short window was cached in memory: %d entries", entries)
	}
	if files := diskSubtitleFiles(t, cacheDir); len(files) != 0 {
		t.Fatalf("cut-short window was cached on disk: %v", files)
	}

	blocked = false
	done, _, err := streamWindow(t, service, libraryID, 3, 60, 120)
	if err != nil {
		t.Fatalf("complete window after cancellation: %v", err)
	}
	if !strings.Contains(string(done), "second line") {
		t.Fatalf("complete window data = %q", done)
	}
	if entries, _ := service.subtitleExtractionCacheSize(); entries != 1 {
		t.Fatalf("complete window cache entries = %d, want 1", entries)
	}
}

func TestSubtitleWindowWaitersShareOneExtractionAndOnlyTheLastCancelStopsIt(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = []byte("0123456789")
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	started := make(chan struct{})
	release := make(chan struct{})
	var startedOnce sync.Once
	cancelled := make(chan struct{}, 1)
	extractor := &fakeWindowSubtitleExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			startedOnce.Do(func() { close(started) })
			select {
			case <-release:
			case <-ctx.Done():
				cancelled <- struct{}{}
				return nil, ctx.Err()
			}
			data := []byte("WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nshared\n")
			_ = emit(data)
			return data, nil
		},
	}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	secondResult := make(chan error, 1)
	firstResult := make(chan error, 1)
	go func() {
		firstResult <- service.StreamSubtitleForSource(firstCtx, "acct", libraryID, "movie-1", "", 3,
			&SubtitleWindow{Start: 60, End: 120}, func([]byte) error { return nil })
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("extraction never started")
	}
	go func() {
		secondResult <- service.StreamSubtitleForSource(context.Background(), "acct", libraryID, "movie-1", "", 3,
			&SubtitleWindow{Start: 60, End: 120}, func([]byte) error { return nil })
	}()
	// Give the second caller time to join the in-flight window.
	deadline := time.Now().Add(2 * time.Second)
	for {
		service.subtitleExtractMu.Lock()
		waiters := 0
		for _, call := range service.subtitleWindowInflight {
			waiters = call.waiters
		}
		service.subtitleExtractMu.Unlock()
		if waiters >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("second caller never joined window extraction (waiters=%d)", waiters)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancelFirst()
	if err := <-firstResult; err == nil {
		t.Fatal("cancelled waiter returned no error")
	}
	select {
	case <-cancelled:
		t.Fatal("extraction was cancelled while a second waiter still needed it")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-secondResult; err != nil {
		t.Fatalf("remaining waiter failed: %v", err)
	}
	_, calls := extractor.snapshot()
	if len(calls) != 1 {
		t.Fatalf("window extractor calls = %d, want 1 shared extraction", len(calls))
	}
	if entries, _ := service.subtitleExtractionCacheSize(); entries != 1 {
		t.Fatalf("cache entries = %d, want 1", entries)
	}
}

func TestSubtitleWindowEmptyResultIsCachedOnDiskAndMemory(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = []byte("0123456789")
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	empty := []byte("WEBVTT\n")
	calls := 0
	extractor := &fakeWindowSubtitleExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			calls++
			if err := emit(empty); err != nil {
				return nil, err
			}
			return empty, nil
		},
	}
	cacheDir := t.TempDir()
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
		SubtitleExtractor:      extractor,
		SubtitleCacheDirectory: cacheDir,
	})
	got, _, err := streamWindow(t, service, libraryID, 3, 360, 420)
	if err != nil {
		t.Fatalf("empty window: %v", err)
	}
	if string(got) != string(empty) {
		t.Fatalf("empty window body = %q, want %q", got, empty)
	}
	entries, _ := service.subtitleExtractionCacheSize()
	if entries != 1 {
		t.Fatalf("empty window cache entries = %d, want 1", entries)
	}
	files := diskSubtitleFiles(t, cacheDir)
	if len(files) != 1 {
		t.Fatalf("empty window disk cache files = %v, want 1", files)
	}
	info, err := os.Stat(files[0])
	if err != nil || info.Size() == 0 {
		t.Fatalf("empty window disk file info = %v, %v", info, err)
	}
	if _, _, err := streamWindow(t, service, libraryID, 3, 360, 420); err != nil {
		t.Fatalf("cached empty window: %v", err)
	}
	if calls != 1 {
		t.Fatalf("empty window extraction calls = %d, want 1", calls)
	}
	// A restarted service answers from disk without extracting.
	service.Close()
	restartedExtractor := &fakeWindowSubtitleExtractor{
		run: func(ctx context.Context, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
			calls++
			return nil, errors.New("must not extract")
		},
	}
	restarted := NewServiceWithOptions(storeForRestart(t, fake, service), Options{
		SubtitleExtractor:      restartedExtractor,
		SubtitleCacheDirectory: cacheDir,
	})
	t.Cleanup(restarted.Close)
	if _, _, err := streamWindow(t, restarted, libraryID, 3, 360, 420); err != nil {
		t.Fatalf("empty window after restart: %v", err)
	}
	if _, hits := restartedExtractor.snapshot(); len(hits) != 0 {
		t.Fatalf("restarted extractor calls = %#v, want disk hit", hits)
	}
}

// storeForRestart returns the connection store from a seeded service. The
// service is the only owner, so tests that restart keep the same store file.
func storeForRestart(t *testing.T, fake *playbackFake, service *Service) *Store {
	t.Helper()
	return service.store
}

func TestSubtitleWindowAnsweredFromCompleteCacheOrExternalStream(t *testing.T) {
	whole := []byte("WEBVTT\n\n00:00:10.000 --> 00:00:12.000\nwhole cached\n")
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = whole
	fake.itemSources = subtitleItemSources("ms-movie-1",
		map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
		embeddedASSStream(3),
	)
	wholeExtractor := &fakeRemoteSubtitleExtractor{fetch: true}
	windowExtractor := &fakeWindowSubtitleExtractor{}
	// The service uses one extractor; make a window-capable one that also serves
	// the whole pass via the same Extract.
	combined := &combinedSubtitleExtractor{whole: wholeExtractor, window: windowExtractor}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: combined})
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3); err != nil {
		t.Fatalf("whole subtitle: %v", err)
	}
	got, chunks, err := streamWindow(t, service, libraryID, 3, 60, 120)
	if err != nil {
		t.Fatalf("window from complete cache: %v", err)
	}
	if string(got) != string(whole) || len(chunks) != 1 {
		t.Fatalf("complete-cache answer = %q chunks=%d, want the complete subtitle", got, len(chunks))
	}
	if _, calls := windowExtractor.snapshot(); len(calls) != 0 {
		t.Fatalf("window extractor calls = %#v, want 0 when complete subtitle cached", calls)
	}

	// External tracks are answered by Jellyfin's own Stream.vtt, not extracted.
	externalFake := newPlaybackFake(t)
	externalFake.subtitleBody = []byte("WEBVTT\n\n00:05:00.000 --> 00:05:02.000\nexternal\n")
	externalFake.itemSources = subtitleItemSources("ms-movie-1",
		map[string]any{"Index": 2, "Type": "Subtitle", "Codec": "subrip", "Language": "eng",
			"IsTextSubtitleStream": true, "DeliveryMethod": "ExternalStream", "SupportsExternalStream": true},
	)
	externalWindow := &fakeWindowSubtitleExtractor{}
	externalService, _, externalLibrary, _ := seedPlaybackService(t, externalFake, Options{SubtitleExtractor: externalWindow})
	external, _, err := streamWindow(t, externalService, externalLibrary, 2, 300, 360)
	if err != nil {
		t.Fatalf("external window: %v", err)
	}
	if !strings.Contains(string(external), "external") {
		t.Fatalf("external window body = %q", external)
	}
	if requests := externalFake.snapshotRequests("subtitle"); len(requests) != 1 {
		t.Fatalf("external subtitle requests = %#v, want 1", requests)
	}
	if direct := externalFake.snapshotRequests("direct"); len(direct) != 0 {
		t.Fatalf("external window touched direct stream: %#v", direct)
	}
	if _, calls := externalWindow.snapshot(); len(calls) != 0 {
		t.Fatalf("external window extractor calls = %#v, want 0", calls)
	}
}

type combinedSubtitleExtractor struct {
	whole  video.RemoteSubtitleExtractor
	window video.RemoteSubtitleWindowExtractor
}

func (c *combinedSubtitleExtractor) Extract(ctx context.Context, url string, index int) ([]byte, error) {
	return c.whole.Extract(ctx, url, index)
}

func (c *combinedSubtitleExtractor) ExtractWindow(ctx context.Context, url string, index int, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
	return c.window.ExtractWindow(ctx, url, index, start, end, emit)
}

func TestSubtitleExtractionEntryLimitFitsSeveralFilms(t *testing.T) {
	if maximumSubtitleExtractionEntries < 360 {
		t.Fatalf("maximumSubtitleExtractionEntries = %d, want room for a few 2-hour films of 60s windows", maximumSubtitleExtractionEntries)
	}
}

func TestSubtitleWindowDiskCacheRemovalFollowsConnection(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = []byte("0123456789")
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	extractor := &fakeWindowSubtitleExtractor{}
	cacheDir := t.TempDir()
	service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{
		SubtitleExtractor:      extractor,
		SubtitleCacheDirectory: cacheDir,
	})
	if _, _, err := streamWindow(t, service, libraryID, 3, 60, 120); err != nil {
		t.Fatalf("window: %v", err)
	}
	if files := diskSubtitleFiles(t, cacheDir); len(files) == 0 {
		t.Fatal("window was not written to disk")
	}
	_ = store
	if err := service.Remove(context.Background(), "acct", connectionID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if files := diskSubtitleFiles(t, cacheDir); len(files) != 0 {
		t.Fatalf("removed connection left window cache files: %v", files)
	}
	entries, _ := service.subtitleExtractionCacheSize()
	if entries != 0 {
		t.Fatalf("removed connection left %d window cache entries", entries)
	}
}

var _ = filepath.Join
