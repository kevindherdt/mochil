package bookstats

import (
	"path/filepath"
	"testing"
	"time"
)

func TestACountIsKeptAcrossRunsButOnlyForTheSameVersionOfTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book-stats.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	store.Put("books", "a1", 1000, modified, Stats{Words: 80000, Pages: 320})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := again.Get("books", "a1", 1000, modified); !ok || got.Words != 80000 || got.Pages != 320 {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
	if _, ok := again.Get("books", "a1", 1001, modified); ok {
		t.Fatal("a file that changed size must be counted again")
	}
	if _, ok := again.Get("books", "a1", 1000, modified.Add(time.Second)); ok {
		t.Fatal("a file that was modified must be counted again")
	}
	if _, ok := again.Get("books", "other", 1000, modified); ok {
		t.Fatal("a book that was never counted has no numbers")
	}
}
