package jellyfinsource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/video"
)

type fakeRemoteSubtitleExtractor struct {
	mu        sync.Mutex
	calls     int
	indexes   []int
	urls      []string
	active    int
	maxActive int
	delay     time.Duration
	block     chan struct{}
	started   chan struct{}
	startOnce sync.Once
	data      []byte
	err       error
	fetch     bool
}

func (f *fakeRemoteSubtitleExtractor) Extract(ctx context.Context, sourceURL string, streamIndex int) ([]byte, error) {
	f.mu.Lock()
	f.calls++
	f.indexes = append(f.indexes, streamIndex)
	f.urls = append(f.urls, sourceURL)
	f.active++
	if f.active > f.maxActive {
		f.maxActive = f.active
	}
	delay := f.delay
	block := f.block
	started := f.started
	data := f.data
	err := f.err
	fetch := f.fetch
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.active--
		f.mu.Unlock()
	}()
	if started != nil {
		f.startOnce.Do(func() { close(started) })
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	if fetch {
		client := &http.Client{Timeout: 5 * time.Second}
		response, requestErr := client.Get(sourceURL)
		if requestErr != nil {
			return nil, requestErr
		}
		defer response.Body.Close()
		body, readErr := io.ReadAll(response.Body)
		if readErr != nil {
			return nil, readErr
		}
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("proxy status %d", response.StatusCode)
		}
		return body, nil
	}
	return data, nil
}

func (f *fakeRemoteSubtitleExtractor) snapshot() (calls int, urls []string, indexes []int, maxActive int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, append([]string(nil), f.urls...), append([]int(nil), f.indexes...), f.maxActive
}

func embeddedASSStream(index int) map[string]any {
	return map[string]any{
		"Index":                  index,
		"Type":                   "Subtitle",
		"Codec":                  "ass",
		"Language":               "eng",
		"Title":                  "English",
		"IsTextSubtitleStream":   true,
		"DeliveryMethod":         "Embed",
		"SupportsExternalStream": false,
	}
}

func subtitleItemSources(mediaSourceID string, streams ...map[string]any) []any {
	list := make([]any, 0, len(streams))
	for _, stream := range streams {
		list = append(list, stream)
	}
	return []any{map[string]any{
		"Id":           mediaSourceID,
		"MediaStreams": list,
	}}
}

func embeddedSubtitleData() []byte {
	return []byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello extracted\n")
}

func TestEmbeddedSubtitleExtractsViaProxyCachesAndClosesProxy(t *testing.T) {
	data := embeddedSubtitleData()
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = data
	fake.itemSources = subtitleItemSources("ms-movie-1",
		map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
		map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac"},
		embeddedASSStream(3),
	)
	extractor := &fakeRemoteSubtitleExtractor{fetch: true}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	got, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
	if err != nil {
		t.Fatalf("Subtitle: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("subtitle = %q", got)
	}
	calls, urls, indexes, _ := extractor.snapshot()
	if calls != 1 || len(indexes) != 1 || indexes[0] != 3 {
		t.Fatalf("extractor calls=%d indexes=%v", calls, indexes)
	}
	proxyURL := urls[0]
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") || !strings.Contains(proxyURL, "/stream/") {
		t.Fatalf("extractor URL is not the loopback proxy: %q", proxyURL)
	}
	for _, forbidden := range []string{fake.server.URL, fake.token, "Token=", "api_key", "static=true"} {
		if strings.Contains(proxyURL, forbidden) {
			t.Fatalf("proxy URL leaked %q: %q", forbidden, proxyURL)
		}
	}
	// Metadata already marked the track embed-only, so the Jellyfin subtitle
	// endpoint was not even attempted.
	if requests := fake.snapshotRequests("subtitle"); len(requests) != 0 {
		t.Fatalf("subtitle endpoint requests = %#v", requests)
	}
	directRequests := fake.snapshotRequests("direct")
	if len(directRequests) < 2 {
		t.Fatalf("direct requests = %d, want preflight + proxy fetch", len(directRequests))
	}
	if directRequests[0].Header.Get("Range") != "bytes=0-0" {
		t.Fatalf("preflight range = %q", directRequests[0].Header.Get("Range"))
	}
	proxyRequest := directRequests[len(directRequests)-1]
	if proxyRequest.Query.Get("MediaSourceId") != "ms-movie-1" ||
		headerValue(proxyRequest.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("proxy upstream request = %#v", proxyRequest)
	}

	// A second call is served from the cache without re-running extraction or
	// touching the direct stream.
	beforeDirect := len(fake.snapshotRequests("direct"))
	again, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
	if err != nil {
		t.Fatalf("second Subtitle: %v", err)
	}
	if string(again) != string(data) {
		t.Fatalf("cached subtitle = %q", again)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 1 {
		t.Fatalf("extractor calls after cache hit = %d, want 1", calls)
	}
	if after := len(fake.snapshotRequests("direct")); after != beforeDirect {
		t.Fatalf("cache hit touched direct stream: %d -> %d", beforeDirect, after)
	}
	if fake.itemLookupCount() != 1 {
		t.Fatalf("item lookup hits = %d, want 1", fake.itemLookupCount())
	}

	// The loopback proxy is closed once extraction returns.
	client := &http.Client{Timeout: 500 * time.Millisecond}
	if response, getErr := client.Get(proxyURL); getErr == nil {
		response.Body.Close()
		t.Fatal("loopback proxy is still accepting requests after extraction")
	}
}

func TestEmbeddedSubtitleFallsBackOn404UsingPlaybackInfoMetadata(t *testing.T) {
	data := embeddedSubtitleData()
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directOnly = true
	fake.directBody = data
	fake.directSources = []any{map[string]any{
		"Id":                  "ms-movie-1",
		"Container":           "mkv",
		"RunTimeTicks":        int64(120 * ticksPerSecond),
		"SupportsDirectPlay":  true,
		"SupportsTranscoding": false,
		"TranscodingUrl":      "",
		"MediaStreams": []any{
			map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
			map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac"},
			embeddedASSStream(3),
		},
	}}
	// The item lookup has only the source id, so the delivery metadata comes
	// from PlaybackInfo after the Jellyfin subtitle endpoint answers 404.
	extractor := &fakeRemoteSubtitleExtractor{fetch: true}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	got, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
	if err != nil {
		t.Fatalf("Subtitle: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("subtitle = %q", got)
	}
	if requests := fake.snapshotRequests("subtitle"); len(requests) != 1 ||
		requests[0].Path != "/Videos/movie-1/ms-movie-1/Subtitles/3/Stream.vtt" {
		t.Fatalf("subtitle endpoint requests = %#v", requests)
	}
	if hits := len(fake.playbackInfoRequests); hits != 1 {
		t.Fatalf("PlaybackInfo hits = %d, want 1", hits)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 1 {
		t.Fatalf("extractor calls = %d, want 1", calls)
	}
}

func TestExternalJellyfinSubtitleStillSkipsExtraction(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.itemSources = subtitleItemSources("ms-movie-1",
		map[string]any{"Index": 2, "Type": "Subtitle", "Codec": "subrip", "Language": "eng",
			"IsTextSubtitleStream": true, "DeliveryMethod": "ExternalStream", "SupportsExternalStream": true},
	)
	extractor := &fakeRemoteSubtitleExtractor{err: errors.New("extractor must not run")}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	data, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 2)
	if err != nil {
		t.Fatalf("Subtitle: %v", err)
	}
	if !strings.Contains(string(data), "Hello") {
		t.Fatalf("subtitle body = %q", data)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 0 {
		t.Fatalf("extractor calls = %d, want 0", calls)
	}
	if requests := fake.snapshotRequests("subtitle"); len(requests) != 1 ||
		requests[0].Path != "/Videos/movie-1/ms-movie-1/Subtitles/2/Stream.vtt" {
		t.Fatalf("subtitle requests = %#v", requests)
	}
	if direct := fake.snapshotRequests("direct"); len(direct) != 0 {
		t.Fatalf("external subtitle touched direct stream: %#v", direct)
	}
}

func TestImageSubtitleRejectedWithoutSpawningExtraction(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1",
		map[string]any{"Index": 4, "Type": "Subtitle", "Codec": "pgssub", "Language": "eng",
			"IsTextSubtitleStream": false, "DeliveryMethod": "Embed", "SupportsExternalStream": false},
	)
	extractor := &fakeRemoteSubtitleExtractor{data: embeddedSubtitleData()}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 4); !errors.Is(err, ErrNotFound) {
		t.Fatalf("image subtitle error = %v, want ErrNotFound", err)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 0 {
		t.Fatalf("extractor calls = %d, want 0", calls)
	}
	if direct := fake.snapshotRequests("direct"); len(direct) != 0 {
		t.Fatalf("image subtitle touched direct stream: %#v", direct)
	}
	if requests := fake.snapshotRequests("subtitle"); len(requests) != 0 {
		t.Fatalf("image subtitle hit Jellyfin endpoint: %#v", requests)
	}
}

func TestConcurrentSubtitleRequestsCoalesceToOneExtraction(t *testing.T) {
	data := embeddedSubtitleData()
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = data
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	release := make(chan struct{})
	started := make(chan struct{})
	extractor := &fakeRemoteSubtitleExtractor{fetch: true, block: release, started: started}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	const callers = 4
	results := make([][]byte, callers)
	errs := make([]error, callers)
	var wait sync.WaitGroup
	for index := 0; index < callers; index++ {
		wait.Add(1)
		go func(slot int) {
			defer wait.Done()
			results[slot], errs[slot] = service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
		}(index)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("extraction never started")
	}
	time.Sleep(50 * time.Millisecond)
	if calls, _, _, _ := extractor.snapshot(); calls != 1 {
		t.Fatalf("concurrent extractor calls before release = %d, want 1", calls)
	}
	close(release)
	wait.Wait()
	for index := 0; index < callers; index++ {
		if errs[index] != nil {
			t.Fatalf("caller %d error = %v", index, errs[index])
		}
		if string(results[index]) != string(data) {
			t.Fatalf("caller %d subtitle = %q", index, results[index])
		}
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 1 {
		t.Fatalf("coalesced extractor calls = %d, want 1", calls)
	}
}

func TestSubtitleExtractionErrorsMapAndNeverLeakToken(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	extractor := &fakeRemoteSubtitleExtractor{err: fmt.Errorf("ffmpeg failed on %s?Token=%s", fake.server.URL, fake.token)}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	_, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
	if !errors.Is(err, ErrBadResponse) {
		t.Fatalf("extraction failure error = %v, want ErrBadResponse", err)
	}
	for _, forbidden := range []string{fake.token, fake.server.URL, "127.0.0.1", "Token="} {
		if strings.Contains(err.Error(), forbidden) {
			t.Fatalf("error leaked %q: %v", forbidden, err)
		}
	}
	_, urls, _, _ := extractor.snapshot()
	if len(urls) != 1 {
		t.Fatalf("extractor URLs = %v", urls)
	}
	for _, forbidden := range []string{fake.token, fake.server.URL} {
		if strings.Contains(urls[0], forbidden) {
			t.Fatalf("extractor URL leaked %q: %q", forbidden, urls[0])
		}
	}
	client := &http.Client{Timeout: 500 * time.Millisecond}
	if response, getErr := client.Get(urls[0]); getErr == nil {
		response.Body.Close()
		t.Fatal("loopback proxy still open after extraction failure")
	}
}

func TestSubtitleExtractionReauthFromDirectStreamPreflight(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directStatus = http.StatusUnauthorized
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	extractor := &fakeRemoteSubtitleExtractor{data: embeddedSubtitleData()}
	service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3); !errors.Is(err, ErrReauth) {
		t.Fatalf("direct preflight auth error = %v, want ErrReauth", err)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 0 {
		t.Fatalf("extractor calls = %d, want 0", calls)
	}
	connection, _ := store.Get("acct", connectionID)
	if !connection.NeedsReauth {
		t.Fatal("needs_reauth was not set after direct stream 401")
	}
}

func TestSubtitleExtractionConcurrencyBound(t *testing.T) {
	streams := make([]map[string]any, 0, 5)
	for index := 0; index < 5; index++ {
		streams = append(streams, embeddedASSStream(10+index))
	}
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1", streams...)
	extractor := &fakeRemoteSubtitleExtractor{data: embeddedSubtitleData(), delay: 120 * time.Millisecond}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	var wait sync.WaitGroup
	errs := make([]error, 5)
	for index := 0; index < 5; index++ {
		wait.Add(1)
		go func(slot int) {
			defer wait.Done()
			_, errs[slot] = service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 10+slot)
		}(index)
	}
	wait.Wait()
	for index, err := range errs {
		if err != nil {
			t.Fatalf("caller %d error = %v", index, err)
		}
	}
	calls, _, _, maxActive := extractor.snapshot()
	if calls != 5 {
		t.Fatalf("extractor calls = %d, want 5", calls)
	}
	if maxActive > maximumConcurrentSubtitleExtractions {
		t.Fatalf("max concurrent extractions = %d, want <= %d", maxActive, maximumConcurrentSubtitleExtractions)
	}
	if maxActive < 2 {
		t.Logf("note: observed max concurrent extractions = %d", maxActive)
	}
}

func TestSubtitleExtractionCacheEntryBoundEvictsOldest(t *testing.T) {
	streams := make([]map[string]any, 0, maximumSubtitleExtractionEntries+1)
	for index := 0; index <= maximumSubtitleExtractionEntries; index++ {
		streams = append(streams, embeddedASSStream(10+index))
	}
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1", streams...)
	extractor := &fakeRemoteSubtitleExtractor{data: embeddedSubtitleData()}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	for index := 0; index <= maximumSubtitleExtractionEntries; index++ {
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 10+index); err != nil {
			t.Fatalf("extract index %d: %v", index, err)
		}
	}
	if calls, _, _, _ := extractor.snapshot(); calls != maximumSubtitleExtractionEntries+1 {
		t.Fatalf("extractor calls = %d, want %d", calls, maximumSubtitleExtractionEntries+1)
	}
	entries, _ := service.subtitleExtractionCacheSize()
	if entries != maximumSubtitleExtractionEntries {
		t.Fatalf("cache entries = %d, want %d", entries, maximumSubtitleExtractionEntries)
	}
	// The newest entry is a hit; the oldest was evicted and extracts again.
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 10+maximumSubtitleExtractionEntries); err != nil {
		t.Fatalf("newest cache hit: %v", err)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != maximumSubtitleExtractionEntries+1 {
		t.Fatalf("extractor calls after newest hit = %d", calls)
	}
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 10); err != nil {
		t.Fatalf("re-extract oldest: %v", err)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != maximumSubtitleExtractionEntries+2 {
		t.Fatalf("extractor calls after oldest evicted re-extract = %d, want %d", calls, maximumSubtitleExtractionEntries+2)
	}
}

func TestSubtitleExtractionCacheByteBoundEvictsOldest(t *testing.T) {
	streams := make([]map[string]any, 0, 9)
	for index := 0; index < 9; index++ {
		streams = append(streams, embeddedASSStream(20+index))
	}
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1", streams...)
	large := append([]byte("WEBVTT\n"), []byte(strings.Repeat("x", 2<<20))...)
	extractor := &fakeRemoteSubtitleExtractor{data: large}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	for index := 0; index < 9; index++ {
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 20+index); err != nil {
			t.Fatalf("extract index %d: %v", index, err)
		}
	}
	entries, bytesUsed := service.subtitleExtractionCacheSize()
	if bytesUsed > maximumSubtitleExtractionCacheBytes {
		t.Fatalf("cache bytes = %d, want <= %d", bytesUsed, maximumSubtitleExtractionCacheBytes)
	}
	if entries >= 9 {
		t.Fatalf("cache entries = %d, want oldest entries evicted", entries)
	}
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 20); err != nil {
		t.Fatalf("re-extract evicted oldest: %v", err)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 10 {
		t.Fatalf("extractor calls = %d, want 10 (oldest evicted by byte bound)", calls)
	}
}

func TestEmbeddedSubtitleExtractionUsesHLSFfmpegPlumbing(t *testing.T) {
	root := t.TempDir()
	capture := filepath.Join(root, "argv.txt")
	script := filepath.Join(root, "ffmpeg.sh")
	body := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf 'WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nFrom HLS ffmpeg\n'
`, capture)
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := video.NewHLSStore(filepath.Join(root, "hls"), script, 1<<20, 1, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
		HLS:                    store,
		SubtitleExtractTimeout: 2 * time.Second,
	})

	data, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
	if err != nil {
		t.Fatalf("Subtitle: %v", err)
	}
	if !strings.Contains(string(data), "From HLS ffmpeg") {
		t.Fatalf("subtitle = %q", data)
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	argv := strings.Join(strings.Split(strings.TrimRight(string(raw), "\n"), "\n"), " ")
	for _, forbidden := range []string{fake.token, fake.server.URL, "Token=", "api_key", "X-Emby-Authorization"} {
		if strings.Contains(argv, forbidden) {
			t.Fatalf("extractor argv leaked %q: %s", forbidden, argv)
		}
	}
	for _, want := range []string{"-i http://127.0.0.1:", "/stream/", "-map 0:3", "-c:s webvtt", "-f webvtt", "pipe:1"} {
		if !strings.Contains(argv, want) {
			t.Fatalf("extractor argv lacks %q: %s", want, argv)
		}
	}
}
