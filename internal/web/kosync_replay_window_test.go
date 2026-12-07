package web

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"mochil/internal/catalog"
	"mochil/internal/reading"
)

// The digest table is published before the queued updates are replayed, so a device that syncs while that replay is
// running queues its update into a table that is already current. Taking the whole queue once left such an update
// unreplayed until the device happened to sync again — which it does not, because the request already returned OK.
// The pass must keep draining until the queue holds nothing this generation has not tried.
func TestKoSyncUpdateQueuedDuringReplayStillLandsInTheSamePass(t *testing.T) {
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
	late := koSyncProgress{
		Document: koSyncPartialMD5(bytes.NewReader([]byte(book.Title))), Progress: "/body/DocFragment[3]",
		Percentage: 0.31, Device: "KOReader", DeviceID: "reader-1", Timestamp: 11,
	}
	// Enqueue once the queue has already been drained for this pass, which is exactly when a real device's request
	// would land: it has just asked, and the digests are being published.
	queued := false
	koSyncReplayHook = func() {
		if queued {
			return
		}
		queued = true
		server.noteUnmatchedKoSync("reader", late)
	}
	defer func() { koSyncReplayHook = nil }()

	server.refreshKoSyncDigests()

	if _, ok := store.Get("default", "books", book.ID); !ok {
		server.koSyncContent.mu.Lock()
		waiting := len(server.koSyncContent.waiting)
		server.koSyncContent.mu.Unlock()
		t.Fatalf("update queued during replay never reached the dashboard (still waiting: %d)", waiting)
	}
}
