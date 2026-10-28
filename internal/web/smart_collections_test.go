package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		if got := len(server.resolveCollection(c)); got != 2 {
			t.Fatalf("resolved %d books", got)
		}
		return
	}
	t.Fatal("collection was saved under another account")
}
