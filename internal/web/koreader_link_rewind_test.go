package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"mochil/internal/reading"
)

// A device that has never synced this copy of a book pushes the position of a passive open -- page one of an epub
// when the library holds the kepub, a re-download, a converted file. Linking it by identity must not take that
// position at face value: the book is already part-way through, and the push would rewind it for every other
// device. The stored position wins, and the device is offered it on its next pull.
func TestPluginFirstLinkDoesNotRewindAnExistingPosition(t *testing.T) {
	server, token := browseTestServer(t)
	dir := t.TempDir()
	store, err := reading.Open(filepath.Join(dir, "reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	server.reading = store
	server.readingSync = reading.NewSyncCoordinator(store)
	known := strings.Repeat("cd", 16)
	if _, err := server.readingSync.Record("reader", "books", "a1", reading.SyncProgress{
		Document: known, Progress: "/body/p[9]", Percentage: 0.62, Device: "phone", DeviceID: "phone-1", Timestamp: 100,
	}, nil); err != nil {
		t.Fatal(err)
	}

	// A different file of the same book: unknown document digest, matched by title and filename instead.
	fresh := strings.Repeat("ab", 16)
	body := `{"progress":"/body/p[1]","percentage":0.01,"timestamp":` + strconv.FormatInt(time.Now().UnixMilli(), 10) +
		`,"filename":"Dune.epub","title":"Dune","authors":"Frank Herbert"}`
	request := httptest.NewRequest(http.MethodPut, "/api/koreader/v1/progress/"+fresh, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	server.koReaderPlugin(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}

	positions := server.reading.List("reader", false)
	var kept *reading.Position
	for index := range positions {
		if positions[index].LibraryID == "books" && positions[index].BookID == "a1" {
			kept = &positions[index]
		}
	}
	if kept == nil {
		t.Fatal("book a1 has no position after the push")
	}
	if kept.Fraction < 0.6 {
		t.Fatalf("a passive open rewound the book: fraction = %v, want the stored 0.62", kept.Fraction)
	}
	// The new copy is linked as well, but the digest the phone has been syncing must stay resolvable.
	if !slices.Contains(kept.KoSyncDocuments, known) {
		t.Fatalf("the known document was dropped: %v", kept.KoSyncDocuments)
	}
}
