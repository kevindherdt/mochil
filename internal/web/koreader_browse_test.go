package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"opdshelf/internal/catalog"
	catalogquery "opdshelf/internal/query"
	"opdshelf/internal/reading"
)

func ptr(value float64) *float64 { return &value }

func browseTestServer(t *testing.T) (*multiServer, string) {
	t.Helper()
	server, token := updateTestServer(t)
	backend := staticBackend{books: []catalog.Book{
		{ID: "a2", Path: "Dune/Dune 2.epub", Title: "Dune Messiah", Authors: []string{"Frank Herbert"}, Series: "Dune", SeriesIndex: ptr(2), Size: 20},
		{ID: "a1", Path: "Dune/Dune 1.epub", Title: "Dune", Authors: []string{"Frank Herbert"}, Series: "Dune", SeriesIndex: ptr(1), Size: 10},
		{ID: "n1", Path: "Neuromancer.epub", Title: "Neuromancer", Authors: []string{"William Gibson"}, Size: 30},
	}}
	library := Library{ID: "books", Name: "Books", Kind: "books", Store: backend}
	server.libraries = []Library{library}
	server.query = catalogquery.New([]catalogquery.Library{{ID: "books", Name: "Books", Kind: "books", Store: backend}})
	collections, err := newCollectionStore(filepath.Join(t.TempDir(), "collections.json"))
	if err != nil {
		t.Fatal(err)
	}
	server.collections = collections
	return server, token
}

func browseRequest(t *testing.T, server *multiServer, token, query string) koReaderBrowse {
	t.Helper()
	response := pluginUpdateRequest(server, http.MethodGet, "/api/koreader/v1/browse?"+query, token)
	if response.Code != http.StatusOK {
		t.Fatalf("browse %s = %d %s", query, response.Code, response.Body.String())
	}
	var result koReaderBrowse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPluginBrowseNeedsAPairedDeviceAndOnlyReads(t *testing.T) {
	server, token := browseTestServer(t)
	if response := pluginUpdateRequest(server, http.MethodGet, "/api/koreader/v1/browse?kind=books", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("browse without a token = %d", response.Code)
	}
	if response := pluginUpdateRequest(server, http.MethodPost, "/api/koreader/v1/browse?kind=books", token); response.Code != http.StatusNotFound {
		t.Fatalf("browse accepted a POST: %d", response.Code)
	}
	if response := pluginUpdateRequest(server, http.MethodGet, "/api/koreader/v1/download/books/n1", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("download without a token = %d", response.Code)
	}
}

func TestPluginBrowseListsBooksSeriesAndAuthors(t *testing.T) {
	server, token := browseTestServer(t)
	books := browseRequest(t, server, token, "kind=books")
	if books.Total != 3 || len(books.Books) != 3 {
		t.Fatalf("books = %+v", books)
	}
	found := browseRequest(t, server, token, "kind=books&q=gibson")
	if len(found.Books) != 1 || found.Books[0].ID != "n1" || found.Books[0].Format != "epub" || found.Books[0].Library != "books" {
		t.Fatalf("search = %+v", found)
	}
	series := browseRequest(t, server, token, "kind=series")
	if len(series.Groups) != 1 || series.Groups[0].Name != "Dune" || series.Groups[0].Count != 2 || series.Groups[0].Library != "books" {
		t.Fatalf("series = %+v", series)
	}
	authors := browseRequest(t, server, token, "kind=authors")
	if authors.Total < 2 {
		t.Fatalf("authors = %+v", authors)
	}
}

func TestPluginBrowseOpensASeriesInVolumeOrderAndPages(t *testing.T) {
	server, token := browseTestServer(t)
	inSeries := browseRequest(t, server, token, "kind=series&series="+url.QueryEscape("Dune")+"&library=books")
	if len(inSeries.Books) != 2 || inSeries.Books[0].ID != "a1" || inSeries.Books[1].ID != "a2" || inSeries.Kind != "books" {
		t.Fatalf("series books = %+v (volumes must be in order)", inSeries)
	}
	second := browseRequest(t, server, token, "kind=series&series=Dune&library=books&limit=1&offset=1")
	if second.Total != 2 || len(second.Books) != 1 || second.Books[0].ID != "a2" {
		t.Fatalf("second page = %+v", second)
	}
	byAuthor := browseRequest(t, server, token, "kind=authors&author="+url.QueryEscape("Frank Herbert")+"&library=books")
	if len(byAuthor.Books) != 2 {
		t.Fatalf("author books = %+v", byAuthor)
	}
}

func TestPluginBrowseRejectsAnUnknownView(t *testing.T) {
	server, token := browseTestServer(t)
	if response := pluginUpdateRequest(server, http.MethodGet, "/api/koreader/v1/browse?kind=videos", token); response.Code != http.StatusBadRequest {
		t.Fatalf("unknown view = %d", response.Code)
	}
}

func TestPluginDownloadSendsTheBookFileOrNotFound(t *testing.T) {
	server, token := browseTestServer(t)
	response := pluginUpdateRequest(server, http.MethodGet, "/api/koreader/v1/download/books/n1", token)
	if response.Code != http.StatusOK || response.Body.String() != "Neuromancer" {
		t.Fatalf("download = %d %q", response.Code, response.Body.String())
	}
	if disposition := response.Header().Get("Content-Disposition"); disposition != "attachment; filename*=UTF-8''Neuromancer.epub" {
		t.Fatalf("disposition = %q", disposition)
	}
	for _, path := range []string{"/api/koreader/v1/download/books/missing", "/api/koreader/v1/download/nowhere/n1", "/api/koreader/v1/download/books", "/api/koreader/v1/download/books/n1%2F..%2Fsecret"} {
		if response := pluginUpdateRequest(server, http.MethodGet, path, token); response.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, response.Code)
		}
	}
}

func TestPluginHomeCountsMatchTheListsItOpens(t *testing.T) {
	server, token := browseTestServer(t)
	home := server.koReaderHomeView("reader", "https://books.example")
	if series := browseRequest(t, server, token, "kind=series"); home.Series != series.Total || home.Series != 1 {
		t.Fatalf("home says %d series, the list has %d (\"Standalone books\" is not a series)", home.Series, series.Total)
	}
	if authors := browseRequest(t, server, token, "kind=authors"); home.Authors != authors.Total {
		t.Fatalf("home says %d authors, the list has %d", home.Authors, authors.Total)
	}
}

func TestPluginHomeContinueReadingSaysWhichBookItIs(t *testing.T) {
	server, _ := browseTestServer(t)
	if _, err := server.reading.Put("reader", reading.Position{LibraryID: "books", BookID: "a1", Fraction: 0.4, UpdatedAt: 100}, 0); err != nil {
		t.Fatal(err)
	}
	home := server.koReaderHomeView("reader", "https://books.example")
	if len(home.Continue) != 1 || home.Continue[0].Book == nil {
		t.Fatalf("continue = %+v", home.Continue)
	}
	book := home.Continue[0].Book
	if book.ID != "a1" || book.Library != "books" || book.Series != "Dune" || book.Format != "epub" {
		t.Fatalf("book = %+v (the plugin needs it to open or fetch the book)", book)
	}
}
