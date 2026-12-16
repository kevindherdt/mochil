package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mochil/internal/catalog"
)

// Generating a cover holds one of the global cover slots across the response write. A stalled
// client must time out so the handler returns and the deferred release frees the slot.
func TestCoverGenerationStalledClientReleasesSlot(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	root := t.TempDir()
	directory := filepath.Join(root, "Author", "Book")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestEPUB(t, filepath.Join(directory, "One.epub"), `<p>Words.</p>`)
	if err := os.WriteFile(filepath.Join(directory, "cover.jpg"), testJPEG(t, 120, 180, 5), 0o644); err != nil {
		t.Fatal(err)
	}
	store := catalog.NewFilesystemStore(root, filepath.Join(t.TempDir(), "cache.json"), catalog.FilesystemOptions{})
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{AllowOpen: true, ReadingState: filepath.Join(t.TempDir(), "reading.json")}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer handler.(interface{ Close() }).Close()
	m := handler.(*managedHandler).Handler.(*multiServer)
	m.coverSlots = make(chan struct{}, 1)
	book := store.Books()[0]

	writer := newStallingResponseWriter()
	t.Cleanup(writer.release)
	request := httptest.NewRequest(http.MethodGet, "/covers/books/"+book.ID, nil)
	finished := make(chan struct{})
	go func() {
		m.cover(writer, request)
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		writer.release()
		<-finished
		t.Fatal("cover handler stayed blocked on a stalled client")
	}
	if got := len(m.coverSlots); got != 0 {
		t.Fatalf("cover slot was not released after the stalled client timed out (held %d)", got)
	}
	writer.mu.Lock()
	deadline := writer.deadline
	writer.mu.Unlock()
	if deadline.IsZero() {
		t.Fatal("cover write never armed the stall deadline")
	}
}
