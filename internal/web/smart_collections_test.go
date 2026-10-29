package web

import (
	"time"

	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"opdshelf/internal/catalog"
	"opdshelf/internal/reading"
	"testing"
)

func smartCollectionRequest(server *multiServer, method, target, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.apiCollections(response, request)
	return response
}

func TestSmartCollectionHoldsASearchAndStaysCurrent(t *testing.T) {
	server, _ := browseTestServer(t)
	created := smartCollectionRequest(server, http.MethodPost, "/api/collections", `{"name":"Herbert","library_id":"books","rule":{"author":"Frank Herbert"}}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var collection savedCollection
	if err := json.Unmarshal(created.Body.Bytes(), &collection); err != nil || collection.Rule == nil || collection.Rule.Author != "Frank Herbert" {
		t.Fatalf("collection = %+v %v", collection, err)
	}
	books := func() []string {
		response := smartCollectionRequest(server, http.MethodGet, "/api/collections/"+collection.ID+"/books", "")
		var views []bookView
		if err := json.Unmarshal(response.Body.Bytes(), &views); err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, view := range views {
			titles = append(titles, view.Title)
		}
		return titles
	}
	if got := books(); len(got) != 2 || got[0] != "Dune" || got[1] != "Dune Messiah" {
		t.Fatalf("books = %v (the author's books, in volume order)", got)
	}
	list := smartCollectionRequest(server, http.MethodGet, "/api/collections?library=books", "")
	var summaries []struct {
		Count int             `json:"count"`
		Rule  *collectionRule `json:"rule"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &summaries); err != nil || len(summaries) != 1 || summaries[0].Count != 2 || summaries[0].Rule == nil {
		t.Fatalf("summaries = %+v %v", summaries, err)
	}
}

func TestSmartCollectionRefusesEmptyRulesAndPickedBooks(t *testing.T) {
	server, _ := browseTestServer(t)
	if response := smartCollectionRequest(server, http.MethodPost, "/api/collections", `{"name":"Nothing","library_id":"books","rule":{"query":"  "}}`); response.Code != http.StatusBadRequest {
		t.Fatalf("an empty search made a collection that would hold the whole library: %d", response.Code)
	}
	created := smartCollectionRequest(server, http.MethodPost, "/api/collections", `{"name":"Gibson","library_id":"books","rule":{"query":"neuromancer"}}`)
	var collection savedCollection
	_ = json.Unmarshal(created.Body.Bytes(), &collection)
	if response := smartCollectionRequest(server, http.MethodPost, "/api/collections/"+collection.ID+"/members", `{"type":"book","library_id":"books","book_id":"a1"}`); response.Code != http.StatusConflict {
		t.Fatalf("adding a picked book to a smart collection = %d", response.Code)
	}
	if response := smartCollectionRequest(server, http.MethodGet, "/api/collections/"+collection.ID+"/books", ""); response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("Neuromancer")) || bytes.Contains(response.Body.Bytes(), []byte("Dune")) {
		t.Fatalf("books = %s", response.Body.String())
	}
}

func TestSmartCollectionShowsInThePluginToo(t *testing.T) {
	server, _ := browseTestServer(t)
	smartCollectionRequest(server, http.MethodPost, "/api/collections", `{"name":"Dune books","library_id":"books","rule":{"series":"Dune"}}`)
	reader := server.readingAccount(httptest.NewRequest(http.MethodGet, "/", nil))
	for _, c := range server.collections.list(reader) {
		if got := len(server.resolveCollection(reader, c)); got != 2 {
			t.Fatalf("resolved %d books", got)
		}
		return
	}
	t.Fatal("collection was saved under another account")
}

func TestSmartCollectionRulesFilterByReadingStateFormatTagAndAge(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	book := catalog.Book{Format: "epub", Tags: []string{"Sci-Fi", "Classic"}, Modified: now.AddDate(0, 0, -3)}
	none, started, done := reading.Position{}, reading.Position{Fraction: .3}, reading.Position{Finished: true, Fraction: 1}
	for _, tc := range []struct {
		name     string
		rule     collectionRule
		position reading.Position
		has      bool
		want     bool
	}{
		{"unread with no place", collectionRule{Status: "unread"}, none, false, true},
		{"unread but started", collectionRule{Status: "unread"}, started, true, false},
		{"reading", collectionRule{Status: "reading"}, started, true, true},
		{"finished is not reading", collectionRule{Status: "reading"}, done, true, false},
		{"finished", collectionRule{Status: "finished"}, done, true, true},
		{"format matches ignoring case", collectionRule{Format: "EPUB"}, none, false, true},
		{"other format", collectionRule{Format: "pdf"}, none, false, false},
		{"tag", collectionRule{Tag: "classic"}, none, false, true},
		{"missing tag", collectionRule{Tag: "romance"}, none, false, false},
		{"added within a week", collectionRule{AddedDays: 7}, none, false, true},
		{"older than two days", collectionRule{AddedDays: 2}, none, false, false},
		{"everything together", collectionRule{Status: "unread", Format: "epub", Tag: "sci-fi", AddedDays: 7}, none, false, true},
	} {
		if got := tc.rule.matchesDetails(book, tc.position, tc.has, now); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	if (collectionRule{Status: "sleeping"}).valid() || (collectionRule{AddedDays: 99999}).valid() || (collectionRule{}).valid() || !(collectionRule{Status: "unread"}).valid() {
		t.Fatal("a rule needs something to filter on, a known state and a sane age")
	}
}

func TestSmartCollectionByReadingStateUsesTheOwnersProgress(t *testing.T) {
	server, _ := browseTestServer(t)
	smartCollectionRequest(server, http.MethodPost, "/api/collections", `{"name":"Unread Dune","library_id":"books","rule":{"series":"Dune","status":"unread"}}`)
	reader := server.readingAccount(httptest.NewRequest(http.MethodGet, "/", nil))
	collection := server.collections.list(reader)[0]
	if got := len(server.resolveCollection(reader, collection)); got != 2 {
		t.Fatalf("nothing is read yet, got %d", got)
	}
	books := server.resolveCollection(reader, collection)
	if _, err := server.reading.Put(reader, reading.Position{LibraryID: "books", BookID: books[0].book.ID, Fraction: .5}, 0); err != nil {
		t.Fatal(err)
	}
	if got := len(server.resolveCollection(reader, collection)); got != 1 {
		t.Fatalf("a started book leaves the unread shelf, got %d", got)
	}
	if got := len(server.resolveCollection("someone-else", collection)); got != 2 {
		t.Fatalf("another account's progress must not count, got %d", got)
	}
}
