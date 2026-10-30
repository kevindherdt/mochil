package filefacts

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type found struct {
	Own string `json:"own"`
}

func TestFactsSurviveARestartButNotAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")
	at := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
	store, _ := Open[found](path)
	store.Put("lib", "a", 10, at, found{Own: "9780306406157"})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Open[found](path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := again.Get("lib", "a", 10, at); !ok || got.Own != "9780306406157" {
		t.Fatalf("%v %v", got, ok)
	}
	if _, ok := again.Get("lib", "a", 11, at); ok {
		t.Fatal("a changed size makes it stale")
	}
	if _, ok := again.Get("lib", "a", 10, at.Add(time.Second)); ok {
		t.Fatal("a changed date makes it stale")
	}
	if _, ok := again.Get("lib", "other", 10, at); ok {
		t.Fatal("an unseen book has no fact")
	}
}

func TestACorruptFileIsReportedNotSilentlyDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")
	if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open[found](path); err == nil {
		t.Fatal("a corrupt store must be an error")
	}
}
