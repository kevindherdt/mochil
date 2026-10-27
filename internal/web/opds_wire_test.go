package web

import (
	"encoding/xml"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"opdshelf/internal/catalog"
)

func TestOPDSWireFeedUsesNewestModificationAndPageNamespace(t *testing.T) {
	older := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	newer := older.Add(24 * time.Hour)
	server := &Server{cfg: Config{BasePath: "/opds", PageStreaming: true}}
	feed := server.feed("Shelf", "urn:test", []catalog.Book{{Modified: newer}, {Modified: older}})

	if feed.Updated != newer.Format(time.RFC3339) || feed.XMLNSPSE == "" {
		t.Fatalf("feed metadata = updated %q pse %q", feed.Updated, feed.XMLNSPSE)
	}
	recorder := httptest.NewRecorder()
	server.writeFeed(recorder, feed, "navigation")
	if got := recorder.Header().Get("Content-Type"); got != atomType+"navigation" {
		t.Fatalf("content type = %q", got)
	}
	var decoded Feed
	if err := xml.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil || decoded.Title != "Shelf" {
		t.Fatalf("decode feed: title=%q err=%v body=%q", decoded.Title, err, recorder.Body.String())
	}
}

func TestOpenSearchEscapesConfiguredCatalogueURL(t *testing.T) {
	server := &Server{cfg: Config{BasePath: "/opds?from=books&kind=all"}}
	recorder := httptest.NewRecorder()
	server.openSearch(recorder, httptest.NewRequest("GET", "/opensearch.xml", nil))

	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "&amp;kind=all/search?q={searchTerms}") {
		t.Fatalf("open search response = %d %q", recorder.Code, recorder.Body.String())
	}
}
