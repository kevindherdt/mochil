package acquisition

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"mochil/internal/catalog"
)

func TestPublicationCacheStoresAndExpiresBooks(t *testing.T) {
	cache := NewPublicationCache(t.TempDir(), 64<<20, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	book := catalog.Book{ID: "one", Path: "/Series/One.epub", Modified: time.Unix(100, 0), Size: 4}
	temporary, target, ok := cache.Begin("library", book)
	if !ok {
		t.Fatal("cache refused a small publication")
	}
	if _, err := temporary.Write([]byte("book")); err != nil {
		t.Fatal(err)
	}
	if !cache.Commit(temporary, target) {
		t.Fatal("cache commit failed")
	}
	file, info, hit := cache.Open("library", book)
	if !hit {
		t.Fatal("expected publication cache hit")
	}
	file.Close()
	if info.Size() != 4 {
		t.Fatalf("cached size = %d, want 4", info.Size())
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	if file, _, hit := cache.Open("library", book); hit {
		file.Close()
		t.Fatal("expected expired publication to be removed")
	}
}

func TestPublicationCacheKeyChangesWithBookRevision(t *testing.T) {
	cache := NewPublicationCache(t.TempDir(), 64<<20, time.Hour, slog.Default())
	first := catalog.Book{ID: "one", Path: "/One.epub", Modified: time.Unix(100, 0)}
	second := first
	second.Modified = time.Unix(200, 0)
	if cache.Path("library", first) == cache.Path("library", second) {
		t.Fatal("book revisions must not share a cache entry")
	}
}

func TestPublicationCacheTouchIsThrottledToHourly(t *testing.T) {
	cache := NewPublicationCache(t.TempDir(), 64<<20, 24*time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	book := catalog.Book{ID: "one", Path: "/Series/One.epub", Modified: time.Unix(100, 0), Size: 4}
	temporary, target, ok := cache.Begin("library", book)
	if !ok {
		t.Fatal("cache refused a small publication")
	}
	if _, err := temporary.Write([]byte("book")); err != nil {
		t.Fatal(err)
	}
	if !cache.Commit(temporary, target) {
		t.Fatal("cache commit failed")
	}
	fresh := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	if err := os.Chtimes(target, fresh, fresh); err != nil {
		t.Fatal(err)
	}
	file, info, hit := cache.Open("library", book)
	if !hit {
		t.Fatal("expected publication cache hit")
	}
	file.Close()
	if !info.ModTime().Equal(fresh) {
		t.Fatalf("open returned mtime %v, want %v", info.ModTime(), fresh)
	}
	afterFresh, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if !afterFresh.ModTime().Equal(fresh) {
		t.Fatalf("hit on a fresh entry changed mtime from %v to %v", fresh, afterFresh.ModTime())
	}
	old := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	file, _, hit = cache.Open("library", book)
	if !hit {
		t.Fatal("expected publication cache hit on an old entry")
	}
	file.Close()
	afterOld, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if !afterOld.ModTime().After(old) || time.Since(afterOld.ModTime()) > time.Minute {
		t.Fatalf("hit on an old entry did not refresh mtime: old=%v new=%v", old, afterOld.ModTime())
	}
}

func TestPublicationCacheMaintainEvictsLeastRecentlyTouched(t *testing.T) {
	directory := t.TempDir()
	cache := NewPublicationCache(directory, 4, 24*time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	first := catalog.Book{ID: "one", Path: "/Series/One.epub", Modified: time.Unix(100, 0), Size: 4}
	second := catalog.Book{ID: "two", Path: "/Series/Two.epub", Modified: time.Unix(200, 0), Size: 4}
	paths := make([]string, 0, 2)
	for _, book := range []catalog.Book{first, second} {
		temporary, target, ok := cache.Begin("library", book)
		if !ok {
			t.Fatal("cache refused a small publication")
		}
		if _, err := temporary.Write([]byte("book")); err != nil {
			t.Fatal(err)
		}
		if !cache.Commit(temporary, target) {
			t.Fatal("cache commit failed")
		}
		paths = append(paths, target)
	}
	old := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	older := old.Add(-time.Hour)
	if err := os.Chtimes(paths[0], old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(paths[1], older, older); err != nil {
		t.Fatal(err)
	}
	file, _, hit := cache.Open("library", first)
	if !hit {
		t.Fatal("expected publication cache hit")
	}
	file.Close()
	cache.MaintainContext(context.Background())
	// first was just refreshed past the hourly touch threshold, so second's
	// older mtime must be the one evicted even though both are over the limit.
	if _, err := os.Stat(paths[0]); err != nil {
		t.Fatalf("refreshed entry was evicted: %v", err)
	}
	if _, err := os.Stat(paths[1]); !os.IsNotExist(err) {
		t.Fatalf("unrefreshed older entry still exists: %v", err)
	}
}

func TestPublicationCacheMaintainTies(t *testing.T) {
	directory := t.TempDir()
	cache := NewPublicationCache(directory, 4, 24*time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	paths := make([]string, 0, 2)
	for _, id := range []string{"one", "two"} {
		book := catalog.Book{ID: id, Path: "/Series/" + id + ".epub", Modified: time.Unix(100, 0), Size: 4}
		temporary, target, ok := cache.Begin("library", book)
		if !ok {
			t.Fatal("cache refused a small publication")
		}
		if _, err := temporary.Write([]byte("book")); err != nil {
			t.Fatal(err)
		}
		if !cache.Commit(temporary, target) {
			t.Fatal("cache commit failed")
		}
		paths = append(paths, target)
	}
	same := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	for _, target := range paths {
		if err := os.Chtimes(target, same, same); err != nil {
			t.Fatal(err)
		}
	}
	cache.MaintainContext(context.Background())
	remaining := 0
	for _, target := range paths {
		if _, err := os.Stat(target); err == nil {
			remaining++
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if remaining != 1 {
		t.Fatalf("tied mtimes left %d entries, want 1", remaining)
	}
}

func BenchmarkPublicationCacheHit(b *testing.B) {
	cache := NewPublicationCache(b.TempDir(), 64<<20, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	book := catalog.Book{ID: "one", Path: "/Series/One.epub", Modified: time.Unix(100, 0), Size: 4}
	temporary, target, ok := cache.Begin("library", book)
	if !ok {
		b.Fatal("cache refused benchmark publication")
	}
	if _, err := temporary.Write([]byte("book")); err != nil {
		b.Fatal(err)
	}
	if !cache.Commit(temporary, target) {
		b.Fatal("cache commit failed")
	}
	b.ResetTimer()
	for range b.N {
		file, _, hit := cache.Open("library", book)
		if !hit {
			b.Fatal("expected cache hit")
		}
		if err := file.Close(); err != nil {
			b.Fatal(err)
		}
	}
}
