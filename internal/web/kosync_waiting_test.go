package web

import (
	"bytes"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"mochil/internal/catalog"
	"mochil/internal/reading"
)

func TestPendingKoSyncKeepsOneUpdatePerUserAndDocument(t *testing.T) {
	t.Parallel()
	server := &multiServer{}
	server.noteUnmatchedKoSync("alice", koSyncProgress{Document: "doc", Progress: "10"})
	server.noteUnmatchedKoSync("bob", koSyncProgress{Document: "doc", Progress: "20"})
	if len(server.koSyncContent.waiting) != 2 {
		t.Fatalf("waiting = %d, want 2: two users on one document must not overwrite each other", len(server.koSyncContent.waiting))
	}
	server.noteUnmatchedKoSync("alice", koSyncProgress{Document: "doc", Progress: "30"})
	if len(server.koSyncContent.waiting) != 2 {
		t.Fatalf("waiting = %d, want 2: a repeat from one user must replace that user's entry", len(server.koSyncContent.waiting))
	}
	for key, update := range server.koSyncContent.waiting {
		if update.username == "alice" && update.progress.Progress != "30" {
			t.Fatalf("alice entry %q kept %q, want the newer update", key, update.progress.Progress)
		}
	}
}

// A replay scans the catalogue outside the digest lock. If a newer update for the same document arrives during
// that scan, the older replay finishing later must not replace it in the waiting queue.
func TestAnOlderKoSyncReplayCannotOverwriteANewerWaitingUpdate(t *testing.T) {
	t.Parallel()
	book := catalog.Book{ID: "one", Path: "One.epub", Title: "One", MediaType: "application/epub+zip", Modified: time.Unix(10, 0)}
	store, err := reading.Open(filepath.Join(t.TempDir(), "reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := &multiServer{
		reading:     store,
		readingSync: reading.NewSyncCoordinator(store),
		libraries:   []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{books: []catalog.Book{book}}}},
	}
	document := koSyncPartialMD5(bytes.NewReader([]byte(book.Title)))
	newer := koSyncProgress{Document: document, Progress: "/body/newer", Percentage: .75, Device: "KOReader", DeviceID: "reader-1", Timestamp: 200}
	older := koSyncProgress{Document: document, Progress: "/body/older", Percentage: .25, Device: "KOReader", DeviceID: "reader-1", Timestamp: 100}
	server.noteUnmatchedKoSync("reader", newer)
	server.noteUnmatchedKoSyncAt("reader", older, 3)
	server.noteUnmatchedKoSync("reader", older)

	server.koSyncContent.mu.Lock()
	waiting := server.koSyncContent.waiting[waitingKoSyncKey("reader", document)].progress
	server.koSyncContent.mu.Unlock()
	if waiting.Percentage != .75 || waiting.Timestamp != 200 {
		t.Fatalf("waiting = %+v, want the newer update B to survive the older replay and request", waiting)
	}

	server.refreshKoSyncDigests()
	position, ok := store.Get("default", "books", book.ID)
	if !ok || position.Fraction != .75 {
		t.Fatalf("recorded position = %+v present=%v, want the newer update's .75", position, ok)
	}
}

type blockingScanBackend struct {
	staticBackend
	mu      sync.Mutex
	calls   int
	blockOn int
	started chan struct{}
	release chan struct{}
}

func (b *blockingScanBackend) Books() []catalog.Book {
	b.mu.Lock()
	b.calls++
	call := b.calls
	b.mu.Unlock()
	if call == b.blockOn {
		close(b.started)
		<-b.release
	}
	return append([]catalog.Book(nil), b.staticBackend.books...)
}

// Replay requeue runs after an unmatched update was already taken out of the waiting map. An update that
// arrived for the same document during that scan is now in the map and must not be replaced by the requeue.
func TestReplayRequeueCannotOverwriteAnUpdateQueuedDuringTheScan(t *testing.T) {
	t.Parallel()
	book := catalog.Book{ID: "one", Path: "One.epub", Title: "One", MediaType: "application/epub+zip", Modified: time.Unix(10, 0)}
	backend := &blockingScanBackend{staticBackend: staticBackend{books: []catalog.Book{book}}, blockOn: 2, started: make(chan struct{}), release: make(chan struct{})}
	store, err := reading.Open(filepath.Join(t.TempDir(), "reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := &multiServer{
		reading:     store,
		readingSync: reading.NewSyncCoordinator(store),
		libraries:   []Library{{ID: "books", Name: "Books", Kind: "books", Store: backend}},
	}
	const document = "00000000000000000000000000000000"
	older := koSyncProgress{Document: document, Progress: "/body/older", Percentage: .25, Device: "KOReader", DeviceID: "reader-1", Timestamp: 100}
	newer := koSyncProgress{Document: document, Progress: "/body/newer", Percentage: .75, Device: "KOReader", DeviceID: "reader-1", Timestamp: 200}
	server.noteUnmatchedKoSync("reader", older)
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.refreshKoSyncDigests()
	}()
	<-backend.started
	server.noteUnmatchedKoSync("reader", newer)
	close(backend.release)
	<-done

	server.koSyncContent.mu.Lock()
	waiting := server.koSyncContent.waiting[waitingKoSyncKey("reader", document)].progress
	server.koSyncContent.mu.Unlock()
	if waiting.Percentage != .75 || waiting.Timestamp != 200 {
		t.Fatalf("waiting = %+v, want the newer update to survive the older requeue", waiting)
	}
}
