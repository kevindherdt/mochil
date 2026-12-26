package web

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The editor leaves any selection out of the Hardcover sync in one request, so "ignore all of Light Novels" is one
// click. Both per-book Hardcover files used to be read back with a 1 MiB cap while nothing bounded the write: past it,
// the next start failed with "open Hardcover link store" and the server did not come up at all.

func TestTheIgnoredListOutgrowsAMegabyteAndStillOpens(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "hardcover-ignored.json")
	var store hardcoverIgnored
	if err := store.open(path); err != nil {
		t.Fatal(err)
	}
	const books = 7000
	batch := make([]ignoredBook, 0, books)
	for i := range books {
		batch = append(batch, ignoredBook{
			Library: "light-novels", Book: fmt.Sprintf("%016x", i),
			Title: fmt.Sprintf("Min-Maxing My TRPG Build in Another World - Volume %02d", i), Authors: []string{"Schuld"},
			Reason: ignoredByYou, At: 1796638582,
		})
	}
	if err := store.addAll(batch); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() <= 1<<20 {
		t.Fatalf("the test must write past 1 MiB to mean anything: size %v, err %v", info.Size(), err)
	}

	var reopened hardcoverIgnored
	if err := reopened.open(path); err != nil {
		t.Fatalf("a list the server wrote itself must open again: %v", err)
	}
	if got := len(reopened.list()); got != books {
		t.Fatalf("reopened %d ignored books, want %d", got, books)
	}
}

func TestAFailedSaveLeavesTheIgnoredListAsItWas(t *testing.T) {
	t.Parallel()
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var store hardcoverIgnored
	if err := store.open(""); err != nil {
		t.Fatal(err)
	}
	store.path = filepath.Join(blocker, "hardcover-ignored.json") // its parent is a file, so every write fails
	if err := store.add(ignoredBook{Library: "books", Book: "b1", Reason: ignoredByYou}); err == nil {
		t.Fatal("the write cannot succeed, so add must say so")
	}
	if store.has("books", "b1") || len(store.list()) != 0 {
		t.Fatal("a book the file does not hold must not read as ignored")
	}
}

func TestTheLinkListOutgrowsAMegabyteAndStillOpens(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "hardcover-links.json")
	const books = 40000
	links := make(map[string]string, books)
	for i := range books {
		links[linkKey("light-novels", fmt.Sprintf("%016x", i))] = fmt.Sprintf("%d", 1000000+i)
	}
	if err := writeJSONFile(path, map[string]any{"links": links}, ".hardcover-links-*"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() <= 1<<20 {
		t.Fatalf("the test must write past 1 MiB to mean anything: size %v, err %v", info.Size(), err)
	}
	store, err := openHardcoverLinks(path)
	if err != nil {
		t.Fatalf("a link file the server wrote itself must open again: %v", err)
	}
	if got := len(store.ids); got != books {
		t.Fatalf("reopened %d links, want %d", got, books)
	}
}
