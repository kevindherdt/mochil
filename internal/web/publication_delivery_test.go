package web

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"mochil/internal/acquisition"
	"mochil/internal/catalog"
)

// A cached publication was served with the cache file's modification time as its validator, while a cache miss
// served the book's. The cache entry is keyed by the book's time and Open touches the file's mtime on every hit as
// its expiry clock, so the validator changed at the cache transition and then advanced on every read: a resumed
// download's If-Range never matched, and If-Modified-Since never produced a 304.
func TestACachedDownloadKeepsOneValidatorSoResumeWorks(t *testing.T) {
	t.Parallel()
	server, _ := browseTestServer(t)
	modified := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	backend := staticBackend{books: []catalog.Book{{
		ID: "a1", Path: "Dune/Dune 1.epub", Title: "Dune", Authors: []string{"Frank Herbert"},
		Size: 32, MediaType: "application/epub+zip", Modified: modified,
	}}}
	server.libraries = []Library{{ID: "books", Name: "Books", Kind: "books", Store: backend}}
	_, book, ok := server.findBook("books/a1")
	if !ok {
		t.Fatal("the fixture book is missing")
	}
	server.publications = acquisition.NewPublicationCache(t.TempDir(), 1<<20, 0, nil)
	content := []byte("the whole book, served from the cache")
	if err := writeCacheEntry(server, book, content); err != nil {
		t.Fatal(err)
	}

	read := func(headers map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/read/books/a1", nil)
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		recorder := httptest.NewRecorder()
		server.readBook(recorder, request)
		return recorder
	}

	first, second := read(nil), read(nil)
	if first.Code != http.StatusOK || !bytes.Equal(first.Body.Bytes(), content) {
		t.Fatalf("cached read = %d, %d bytes", first.Code, first.Body.Len())
	}
	validator := first.Header().Get("Last-Modified")
	if validator == "" {
		t.Fatal("a cached read carries no Last-Modified, so a download can never be resumed")
	}
	if want := modified.Format(http.TimeFormat); validator != want {
		t.Fatalf("Last-Modified = %q, want the book's own %q", validator, want)
	}
	if second.Header().Get("Last-Modified") != validator {
		t.Fatalf("the validator moved between two reads of the same cached bytes: %q then %q", validator, second.Header().Get("Last-Modified"))
	}

	// What a download manager does with the validator from the first response.
	resumed := read(map[string]string{"Range": "bytes=4-", "If-Range": validator})
	if resumed.Code != http.StatusPartialContent {
		t.Fatalf("resume with the validator the server itself handed out = %d, want 206", resumed.Code)
	}
	if want := fmt.Sprintf("bytes 4-%d/%d", len(content)-1, len(content)); resumed.Header().Get("Content-Range") != want {
		t.Fatalf("Content-Range = %q, want %q", resumed.Header().Get("Content-Range"), want)
	}

	// And a conditional read is a 304 rather than the whole book again.
	conditional := read(map[string]string{"If-Modified-Since": validator})
	if conditional.Code != http.StatusNotModified {
		t.Fatalf("If-Modified-Since with the server's own validator = %d, want 304", conditional.Code)
	}
}

func writeCacheEntry(server *multiServer, book catalog.Book, content []byte) error {
	return os.WriteFile(server.publications.Path("books", book), content, 0o600)
}
