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

// An update queued after the replay has drained the queue but before the pass clears running must still be
// replayed. The pass decides "again" and updates running in one lock hold, so an update arriving in that window
// cannot miss the scan and then see running cleared with no pass scheduled.
func TestKoSyncUpdateQueuedAfterReplayStillLands(t *testing.T) {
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
		Document: koSyncPartialMD5(bytes.NewReader([]byte(book.Title))), Progress: "/body/DocFragment[4]",
		Percentage: 0.62, Device: "KOReader", DeviceID: "reader-1", Timestamp: 12,
	}
	queued := false
	koSyncPostReplayHook = func() {
		if queued {
			return
		}
		queued = true
		// The pass is still marked running here, so the catch-up check started by queueing the update returns without
		// starting anything: only the pass's own completion decision can notice this update.
		server.noteUnmatchedKoSyncAt("reader", late, 0)
		server.startKoSyncDigestRefreshIfBehind(0)
	}
	defer func() { koSyncPostReplayHook = nil }()

	server.refreshKoSyncDigests()

	waitForCondition(t, "update queued after replay to reach the dashboard", func() bool {
		position, landed := store.Get("default", "books", book.ID)
		server.koSyncContent.mu.Lock()
		running := server.koSyncContent.running
		server.koSyncContent.mu.Unlock()
		return landed && position.Fraction == .62 && !running
	})
}

// Digest passes run under contained, which recovers a panic without re-panicking. A panic while replaying the
// queue must therefore still clear running, or every later request would think a pass is under way and
// content-hash matching would never refresh again.
func TestKoSyncDigestPanicDuringReplayClearsRunning(t *testing.T) {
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
	koSyncReplayHook = func() { panic("replay failed") }
	defer func() { koSyncReplayHook = nil }()

	contained("kosync digests", server.refreshKoSyncDigests)

	server.koSyncContent.mu.Lock()
	running := server.koSyncContent.running
	server.koSyncContent.mu.Unlock()
	if running {
		t.Fatal("a panic during replay left the digest pass marked running, so matching would never refresh again")
	}
}

// A book added after a digest pass published its table must be found by the next sync. The fresh table makes the
// lookup skip starting a pass, so the queued update itself has to ask for one rather than waiting for the device
// to sync again.
func TestKoSyncUpdateForABookAddedAfterTheDigestPassStillLands(t *testing.T) {
	t.Parallel()
	backend := &removableBackend{}
	store, err := reading.Open(filepath.Join(t.TempDir(), "reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := &multiServer{
		reading:     store,
		readingSync: reading.NewSyncCoordinator(store),
		libraries:   []Library{{ID: "books", Name: "Books", Kind: "books", Store: backend}},
	}
	server.refreshKoSyncDigests()

	book := catalog.Book{ID: "one", Path: "Series/One.epub", Title: "One", MediaType: "application/epub+zip", Modified: time.Unix(10, 0)}
	backend.mu.Lock()
	backend.books = []catalog.Book{book}
	backend.mu.Unlock()

	progress := koSyncProgress{
		Document: koSyncPartialMD5(bytes.NewReader([]byte(book.Title))), Progress: "/body/DocFragment[2]",
		Percentage: 0.42, Device: "KOReader", DeviceID: "reader-1", Timestamp: 10,
	}
	if !server.placeKoSyncUpdate("reader", progress, 0) {
		t.Fatal("the update was not queued")
	}
	waitForCondition(t, "book added after the digest pass to receive its sync", func() bool {
		position, ok := store.Get("default", "books", book.ID)
		return ok && position.Fraction == .42
	})
}
