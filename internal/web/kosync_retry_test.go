package web

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"mochil/internal/catalog"
	"mochil/internal/reading"
)

// A digest pass replays the updates queued during it, so an update that arrives while a pass is finishing must be
// carried into the same pass rather than asking for another one. What stays true from the original guard is the other
// half: a pass must not keep asking for another pass, or an update that can never be placed becomes a refresh loop.
func TestKoSyncPassDoesNotRequestAnotherPassAfterReplayingItsQueue(t *testing.T) {
	book := catalog.Book{ID: "one", Path: "Series/One.epub", Title: "One", MediaType: "application/epub+zip", Modified: time.Unix(10, 0)}
	store, err := reading.Open(filepath.Join(t.TempDir(), "reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := &multiServer{
		reading:     store,
		readingSync: reading.NewSyncCoordinator(store),
		libraries:   []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{books: []catalog.Book{book}}}},
	}
	queued := false
	koSyncReplayHook = func() {
		if queued {
			return
		}
		queued = true
		server.noteUnmatchedKoSync("reader", koSyncProgress{
			Document: koSyncPartialMD5(bytes.NewReader([]byte(book.Title))), Progress: "/body/DocFragment[2]",
			Percentage: 0.42, Device: "KOReader", DeviceID: "reader-1", Timestamp: 10,
		})
	}
	defer func() { koSyncReplayHook = nil }()

	server.refreshKoSyncDigests()

	server.koSyncContent.mu.Lock()
	refreshed := server.koSyncContent.refreshed
	waiting := len(server.koSyncContent.waiting)
	server.koSyncContent.mu.Unlock()
	if waiting != 0 {
		t.Fatalf("waiting = %d, want the update queued during the pass replayed by that same pass", waiting)
	}
	if refreshed.IsZero() {
		t.Fatal("the pass asked for another pass it did not need, so every unmatched update would loop")
	}
}
