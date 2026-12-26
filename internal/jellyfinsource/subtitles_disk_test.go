package jellyfinsource

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func diskSubtitleFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".vtt") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk subtitle cache: %v", err)
	}
	return files
}

func diskSubtitleBytes(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	for _, path := range diskSubtitleFiles(t, root) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
	}
	return total
}

func TestEmbeddedSubtitleVersionRequestUsesChosenSource(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.itemSources = []any{
		map[string]any{
			"Id": "ms-first",
			"MediaStreams": []any{
				map[string]any{
					"Index": 2, "Type": "Subtitle", "Codec": "subrip", "Language": "eng",
					"IsTextSubtitleStream": true, "DeliveryMethod": "ExternalStream", "SupportsExternalStream": true,
				},
			},
		},
		map[string]any{
			"Id": "ms-second",
			"MediaStreams": []any{
				map[string]any{
					"Index": 4, "Type": "Subtitle", "Codec": "subrip", "Language": "fra",
					"IsTextSubtitleStream": true, "DeliveryMethod": "ExternalStream", "SupportsExternalStream": true,
				},
			},
		},
	}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

	if _, err := service.SubtitleForSource(context.Background(), "acct", libraryID, "movie-1", "ms-second", 4); err != nil {
		t.Fatalf("second version subtitle: %v", err)
	}
	requests := fake.snapshotRequests("subtitle")
	if len(requests) != 1 || requests[0].Path != "/Videos/movie-1/ms-second/Subtitles/4/Stream.vtt" {
		t.Fatalf("second version subtitle requests = %#v", requests)
	}

	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 2); err != nil {
		t.Fatalf("legacy subtitle: %v", err)
	}
	requests = fake.snapshotRequests("subtitle")
	if len(requests) != 2 || requests[1].Path != "/Videos/movie-1/ms-first/Subtitles/2/Stream.vtt" {
		t.Fatalf("legacy subtitle requests = %#v", requests)
	}
}

func TestEmbeddedSubtitleExtractionSurvivesClientLeaving(t *testing.T) {
	data := embeddedSubtitleData()
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = data
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	release := make(chan struct{})
	started := make(chan struct{})
	extractor := &fakeRemoteSubtitleExtractor{fetch: true, block: release, started: started}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleExtractor: extractor})

	ctx, cancel := context.WithCancel(context.Background())
	firstErr := make(chan error, 1)
	go func() {
		_, err := service.Subtitle(ctx, "acct", libraryID, "movie-1", 3)
		firstErr <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("extraction never started")
	}
	cancel()
	select {
	case err := <-firstErr:
		if err == nil {
			t.Fatal("expected the cancelled caller to return an error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled caller did not return")
	}
	close(release)

	deadline := time.Now().Add(5 * time.Second)
	var again []byte
	var err error
	for time.Now().Before(deadline) {
		again, err = service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("subtitle after background extraction: %v", err)
	}
	if string(again) != string(data) {
		t.Fatalf("subtitle = %q, want %q", again, data)
	}
	if calls, _, _, _ := extractor.snapshot(); calls != 1 {
		t.Fatalf("extractor calls = %d, want 1 (background extraction was cancelled with the client)", calls)
	}
}

func TestEmbeddedSubtitleExtractionPersistsAcrossRestartAndConnectionRemoval(t *testing.T) {
	data := embeddedSubtitleData()
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.directBody = data
	fake.itemSources = subtitleItemSources("ms-movie-1", embeddedASSStream(3))
	cacheDir := t.TempDir()
	firstExtractor := &fakeRemoteSubtitleExtractor{fetch: true}
	service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{
		SubtitleExtractor:      firstExtractor,
		SubtitleCacheDirectory: cacheDir,
	})
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3); err != nil {
		t.Fatalf("first extraction: %v", err)
	}
	if files := diskSubtitleFiles(t, cacheDir); len(files) == 0 {
		t.Fatal("extraction was not written to the on-disk cache")
	}
	service.Close()

	secondExtractor := &fakeRemoteSubtitleExtractor{fetch: true}
	restarted := NewServiceWithOptions(store, Options{
		SubtitleExtractor:      secondExtractor,
		SubtitleCacheDirectory: cacheDir,
	})
	t.Cleanup(restarted.Close)
	got, err := restarted.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3)
	if err != nil {
		t.Fatalf("subtitle after restart: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("subtitle after restart = %q, want %q", got, data)
	}
	if calls, _, _, _ := secondExtractor.snapshot(); calls != 0 {
		t.Fatalf("extractor calls after restart = %d, want 0 (served from disk)", calls)
	}

	if err := restarted.Remove(context.Background(), "acct", connectionID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if files := diskSubtitleFiles(t, cacheDir); len(files) != 0 {
		t.Fatalf("removed connection left %d subtitle cache file(s): %v", len(files), files)
	}
}

func TestEmbeddedSubtitleDiskCacheStaysWithinLimitAndEvictsOldest(t *testing.T) {
	streams := make([]map[string]any, 0, 9)
	for index := 0; index < 9; index++ {
		streams = append(streams, embeddedASSStream(20+index))
	}
	fake := newPlaybackFake(t)
	fake.subtitleStatus = http.StatusNotFound
	fake.itemSources = subtitleItemSources("ms-movie-1", streams...)
	large := append([]byte("WEBVTT\n"), []byte(strings.Repeat("x", 2<<20))...)
	cacheDir := t.TempDir()
	extractor := &fakeRemoteSubtitleExtractor{data: large}
	service, store, libraryID, _ := seedPlaybackService(t, fake, Options{
		SubtitleExtractor:      extractor,
		SubtitleCacheDirectory: cacheDir,
	})
	for index := 0; index < 9; index++ {
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 20+index); err != nil {
			t.Fatalf("extract index %d: %v", index, err)
		}
	}
	files := diskSubtitleFiles(t, cacheDir)
	if len(files) == 0 {
		t.Fatal("no subtitle cache files were written")
	}
	if used := diskSubtitleBytes(t, cacheDir); used > maximumSubtitleExtractionCacheBytes {
		t.Fatalf("disk cache bytes = %d, want <= %d", used, maximumSubtitleExtractionCacheBytes)
	}
	if len(files) >= 9 {
		t.Fatalf("disk cache files = %d, want oldest entries evicted", len(files))
	}
	service.Close()

	restartedExtractor := &fakeRemoteSubtitleExtractor{data: large}
	restarted := NewServiceWithOptions(store, Options{
		SubtitleExtractor:      restartedExtractor,
		SubtitleCacheDirectory: cacheDir,
	})
	t.Cleanup(restarted.Close)
	if _, err := restarted.Subtitle(context.Background(), "acct", libraryID, "movie-1", 28); err != nil {
		t.Fatalf("newest disk hit: %v", err)
	}
	if calls, _, _, _ := restartedExtractor.snapshot(); calls != 0 {
		t.Fatalf("newest subtitle re-extracted from disk: calls = %d, want 0", calls)
	}
	if _, err := restarted.Subtitle(context.Background(), "acct", libraryID, "movie-1", 20); err != nil {
		t.Fatalf("oldest re-extract: %v", err)
	}
	if calls, _, _, _ := restartedExtractor.snapshot(); calls != 1 {
		t.Fatalf("evicted oldest subtitle extractor calls = %d, want 1", calls)
	}
}
