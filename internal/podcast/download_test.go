package podcast

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"opdshelf/internal/jobs"
)

func TestDownloaderPublishesStreamingJobProgress(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "524288")
		_, _ = w.Write(bytes.Repeat([]byte("a"), 262144))
		if flush, ok := w.(http.Flusher); ok {
			flush.Flush()
		}
		<-release
		_, _ = w.Write(bytes.Repeat([]byte("b"), 262144))
	}))
	defer server.Close()
	downloader := NewDownloader(t.TempDir(), server.Client(), 1<<20)
	defer downloader.Close()
	downloader.Start(Episode{ID: "progress", MediaURL: server.URL})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, state := range downloader.Jobs() {
			if state.Key == "progress" && state.ProgressCurrent >= 262144 {
				if state.ProgressTotal != 524288 || state.ProgressMessage != "Downloading episode" {
					t.Fatalf("progress = %#v", state)
				}
				close(release)
				if err := downloader.pool.Wait(context.Background(), "progress"); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	t.Fatal("download progress was not published")
}

func TestDownloaderReconcileRetentionAndStats(t *testing.T) {
	root := t.TempDir()
	downloader := NewDownloader(root, nil, 1024)
	defer downloader.Close()
	episodes := []Episode{
		{ID: "new", Published: time.Unix(30, 0)},
		{ID: "middle", Published: time.Unix(20, 0)},
		{ID: "old", Published: time.Unix(10, 0)},
	}
	for _, episode := range episodes {
		if err := os.WriteFile(filepath.Join(root, episode.ID+".media"), []byte("1234"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	downloader.Reconcile(Feed{Episodes: episodes, Policy: FeedPolicy{RetainDownloads: 2}}, nil)
	if _, ok := downloader.Path("old"); ok {
		t.Fatal("old download was not removed")
	}
	if _, ok := downloader.Path("new"); !ok {
		t.Fatal("new download was removed")
	}
	stats := downloader.Stats()
	if stats.Files != 2 || stats.Bytes != 8 || stats.MaxBytes != 1024 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestDownloaderReconcileStartsOptInDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("episode"))
	}))
	defer server.Close()
	downloader := NewDownloader(t.TempDir(), server.Client(), 1024)
	defer downloader.Close()
	downloader.Reconcile(Feed{
		Episodes: []Episode{{ID: "new", MediaURL: server.URL, Published: time.Now()}},
		Policy:   FeedPolicy{AutoDownload: true, RetainDownloads: 1},
	}, nil)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := downloader.Path("new"); ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("download did not complete: %+v", downloader.Status("new"))
}

func TestDownloaderReconcileDeletesOnlyExpiredPlayedDownloads(t *testing.T) {
	root := t.TempDir()
	downloader := NewDownloader(root, nil, 1024)
	defer downloader.Close()
	episodes := []Episode{{ID: "old-played"}, {ID: "recent-played"}, {ID: "unplayed"}}
	for _, episode := range episodes {
		if err := os.WriteFile(filepath.Join(root, episode.ID+".media"), []byte("saved"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	downloader.Reconcile(Feed{Episodes: episodes, Policy: FeedPolicy{DeletePlayedAfterDays: 7}}, func(id string) (time.Time, bool) {
		switch id {
		case "old-played":
			return now.Add(-8 * 24 * time.Hour), true
		case "recent-played":
			return now.Add(-6 * 24 * time.Hour), true
		default:
			return time.Time{}, false
		}
	})
	if _, ok := downloader.Path("old-played"); ok {
		t.Fatal("expired played download was not removed")
	}
	for _, id := range []string{"recent-played", "unplayed"} {
		if _, ok := downloader.Path(id); !ok {
			t.Fatalf("%s download was removed", id)
		}
	}
}

func TestDownloaderDoesNotRedownloadExpiredPlayedEpisode(t *testing.T) {
	root := t.TempDir()
	downloader := NewDownloader(root, nil, 1024)
	defer downloader.Close()
	if err := os.WriteFile(filepath.Join(root, "played.media"), []byte("saved"), 0o600); err != nil {
		t.Fatal(err)
	}
	downloader.Reconcile(Feed{
		Episodes: []Episode{{ID: "played", MediaURL: "://must-not-download", Published: time.Now()}},
		Policy:   FeedPolicy{AutoDownload: true, RetainDownloads: 1, DeletePlayedAfterDays: 1},
	}, func(string) (time.Time, bool) { return time.Now().Add(-48 * time.Hour), true })
	if _, ok := downloader.Path("played"); ok {
		t.Fatal("expired played download was retained")
	}
	if state := downloader.Status("played"); state.Status != "" {
		t.Fatalf("expired played episode was queued again: %+v", state)
	}
}

func TestDownloaderReportsAndRetriesFailedEpisodes(t *testing.T) {
	downloader := NewDownloader(t.TempDir(), nil, 1024)
	downloader.state["failed"] = Download{EpisodeID: "failed", Status: "failed", Error: "offline"}
	downloader.state["removed"] = Download{EpisodeID: "removed", Status: "failed", Error: "offline"}
	if stats := downloader.Stats(); stats.Failed != 2 {
		t.Fatalf("failed stats = %+v", stats)
	}
	if retried := downloader.RetryFailed([]Episode{{ID: "failed", MediaURL: "://invalid"}}); retried != 1 {
		t.Fatalf("retried = %d", retried)
	}
	downloader.Close()
}

func TestDownloaderRestoresFailedJobProgressForRetry(t *testing.T) {
	root := t.TempDir()
	pool, err := jobs.NewPersistent(1, 2, filepath.Join(root, "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	err = pool.Do(context.Background(), "episode", func(ctx context.Context) error {
		jobs.Report(ctx, 123, 456, "Downloading episode")
		return errors.New("offline")
	})
	if err == nil {
		t.Fatal("failed job unexpectedly succeeded")
	}
	pool.Close()
	downloader := NewDownloader(root, nil, 1024)
	state := downloader.Status("episode")
	if state.Status != "failed" || state.Bytes != 123 {
		t.Fatalf("restored download = %#v", state)
	}
	if retried := downloader.RetryFailed([]Episode{{ID: "episode", MediaURL: "://invalid"}}); retried != 1 {
		t.Fatalf("retried = %d", retried)
	}
	downloader.Close()
}
