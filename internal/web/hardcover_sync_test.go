package web

import (
	"io"
	"net/http"
	"opdshelf/internal/accounts"
	"opdshelf/internal/catalog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"opdshelf/internal/enrichment"
	"opdshelf/internal/reading"
)

type shelfRecorder struct {
	mu       sync.Mutex
	changes  []string
	searches int
}

func (r *shelfRecorder) add(change string) {
	r.mu.Lock()
	r.changes = append(r.changes, change)
	r.mu.Unlock()
}
func (r *shelfRecorder) got() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.changes...)
}

// fakeHardcover answers like Hardcover for one book, "Dune" by Frank Herbert, and records what is written.
func fakeHardcover(recorder *shelfRecorder) *enrichment.Hardcover {
	return enrichment.NewHardcover("token", &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(request.Body)
		body := string(raw)
		response := `{"data":{}}`
		switch {
		case strings.Contains(body, "SearchBooks"):
			recorder.mu.Lock()
			recorder.searches++
			recorder.mu.Unlock()
			response = `{"data":{"search":{"ids":[5]}}}`
		case strings.Contains(body, "BookDetails"):
			response = `{"data":{"books":[{"id":5,"title":"Dune","slug":"dune","contributions":[{"author":{"name":"Frank Herbert"}}]}]}}`
		case strings.Contains(body, "CurrentUser"):
			response = `{"data":{"me":[{"id":7}]}}`
		case strings.Contains(body, "ExistingShelfEntry"):
			response = `{"data":{"user_books":[]}}`
		case strings.Contains(body, "AddToShelf"):
			recorder.add(body)
			response = `{"data":{"insert_user_book":{"error":null}}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
	})})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func waitForShelf(t *testing.T, recorder *shelfRecorder, count int) []string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if got := recorder.got(); len(got) >= count {
			return got
		}
	}
	return recorder.got()
}

func TestReadingABookReachesTheHardcoverShelfInTheBackground(t *testing.T) {
	server, _ := browseTestServer(t) // "Dune" by Frank Herbert is book a1 in library "books"
	recorder := &shelfRecorder{}
	server.hardcover = fakeHardcover(recorder)
	server.startHardcoverSync()
	if _, err := server.reading.Put("reader", reading.Position{LibraryID: "books", BookID: "a1", Fraction: .1}, 0); err != nil {
		t.Fatal(err)
	}
	got := waitForShelf(t, recorder, 1)
	if len(got) != 1 || !strings.Contains(got[0], `"status":2`) || !strings.Contains(got[0], `"book":5`) {
		t.Fatalf("shelf writes = %v, want one 'currently reading' for Hardcover book 5", got)
	}
}

func TestOnlyAdministratorsReadingReachesHardcover(t *testing.T) {
	server, _ := browseTestServer(t)
	if !server.hardcoverAccount("anyone") {
		t.Fatal("a one-user server (no accounts) must send its reading")
	}
	store, err := accounts.Open(filepath.Join(t.TempDir(), "accounts.json"), "owner", "owner password")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := store.Create("reader", "reader password", accounts.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := store.IdentityByUsername("owner")
	server.accounts = store
	recorder := &shelfRecorder{}
	server.hardcover = fakeHardcover(recorder)
	if sent, _ := server.sendToHardcover(hardcoverJob{account: reader.ID, event: reading.Reading, library: "books", book: "a1"}); sent {
		t.Fatal("a regular user's reading went to the administrator's Hardcover account")
	}
	if sent, err := server.sendToHardcover(hardcoverJob{account: owner.ID, event: reading.Reading, library: "books", book: "a1"}); !sent || err != nil {
		t.Fatal("the administrator's reading was not sent")
	}
	if got := recorder.got(); len(got) != 1 {
		t.Fatalf("shelf writes = %v, want exactly the administrator's", got)
	}
	if sent, _ := server.sendToHardcover(hardcoverJob{account: owner.ID, event: reading.Reading, library: "books", book: "missing"}); sent {
		t.Fatal("a book that is not in any library was sent")
	}
}

func TestABookAlreadyInProgressIsAnnouncedOncePerRun(t *testing.T) {
	server, _ := browseTestServer(t)
	if _, err := server.reading.Put("reader", reading.Position{LibraryID: "books", BookID: "a1", Fraction: .3}, 0); err != nil {
		t.Fatal(err) // progress saved before the module was switched on
	}
	recorder := &shelfRecorder{}
	server.hardcover = fakeHardcover(recorder)
	server.startHardcoverSync()
	for base := int64(1); base <= 3; base++ {
		if _, err := server.reading.Put("reader", reading.Position{LibraryID: "books", BookID: "a1", Fraction: .3 + float64(base)/10}, base); err != nil {
			t.Fatal(err)
		}
	}
	got := waitForShelf(t, recorder, 1)
	time.Sleep(1500 * time.Millisecond)
	if got = recorder.got(); len(got) != 1 {
		t.Fatalf("shelf writes = %d, want one even after three page turns", len(got))
	}
}

func TestAHardcoverBookChosenInMetadataIsUsedWithoutSearching(t *testing.T) {
	server, _ := browseTestServer(t)
	overrides, err := catalog.OpenOverrideStore(filepath.Join(t.TempDir(), "overrides.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := overrides.SetArtwork("books", "a1", "https://assets.hardcover.app/dune.jpg", "Hardcover", "777"); err != nil {
		t.Fatal(err)
	}
	server.metadataOverrides = overrides
	recorder := &shelfRecorder{}
	server.hardcover = fakeHardcover(recorder)
	if sent, err := server.sendToHardcover(hardcoverJob{account: "anyone", event: reading.Reading, library: "books", book: "a1"}); !sent || err != nil {
		t.Fatalf("sent=%v err=%v", sent, err)
	}
	if got := recorder.got(); len(got) != 1 || !strings.Contains(got[0], `"book":777`) || recorder.searches != 0 {
		t.Fatalf("writes=%v searches=%d, want the linked book 777 and no search", got, recorder.searches)
	}
}
