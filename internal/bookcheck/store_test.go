package bookcheck

import (
	"path/filepath"
	"testing"
	"time"
)

func TestFindingsSurviveARestartButNotAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.json")
	at := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
	store, _ := Open(path)
	store.Put("lib", "a", 10, at, []string{"no_cover"})
	store.Put("lib", "b", 10, at, nil)
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := again.Get("lib", "a", 10, at); !ok || len(got) != 1 || got[0] != "no_cover" {
		t.Fatalf("a = %v %v", got, ok)
	}
	if got, ok := again.Get("lib", "b", 10, at); !ok || len(got) != 0 {
		t.Fatalf("a clean book is a finding too: %v %v", got, ok)
	}
	if _, ok := again.Get("lib", "a", 11, at); ok {
		t.Fatal("a changed size makes the finding stale")
	}
	if _, ok := again.Get("lib", "a", 10, at.Add(time.Second)); ok {
		t.Fatal("a changed date makes the finding stale")
	}
	if _, ok := again.Get("lib", "never", 10, at); ok {
		t.Fatal("an unchecked book has no finding")
	}
}
