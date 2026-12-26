package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mochil/internal/catalog"
)

func writeTestCBZ(t *testing.T, path string, pages ...[]byte) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	for index, page := range pages {
		writer, err := archive.Create(fmt.Sprintf("page%d.png", index+1))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReadiumEntriesAreServedInertWhenOpenedDirectly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTestEPUB(t, filepath.Join(root, "One.epub"), `<p>A chapter</p><script>document.title = "ran"</script>`)
	store := catalog.NewFilesystemStore(root, filepath.Join(t.TempDir(), "cache.json"), catalog.FilesystemOptions{})
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	book := store.Books()[0]
	handler, err := NewMulti(MultiConfig{AllowOpen: true, ReadingState: filepath.Join(t.TempDir(), "reading.json")},
		[]Library{{ID: "books", Name: "Books", Kind: "books", Store: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"c0.xhtml", "manifest.json"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/readium/books/"+book.ID+"/"+entry, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s: status %d", entry, response.Code)
		}
		policy := response.Header().Get("Content-Security-Policy")
		if !strings.Contains(policy, "sandbox") || !strings.Contains(policy, "script-src 'none'") {
			t.Fatalf("%s: policy %q does not keep scripts from running", entry, policy)
		}
	}
}

func TestReadiumServesCBZComicAsFixedLayoutWithPositions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	first := []byte("\x89PNG\r\n\x1a\nfirst page bytes")
	second := []byte("\x89PNG\r\n\x1a\nsecond page bytes")
	writeTestCBZ(t, filepath.Join(root, "manga.cbz"), first, second)
	store := catalog.NewFilesystemStore(root, filepath.Join(t.TempDir(), "cache.json"), catalog.FilesystemOptions{})
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	books := store.Books()
	if len(books) != 1 || books[0].Format != "cbz" || books[0].PageCount != 2 {
		t.Fatalf("scanned books: %+v", books)
	}
	book := books[0]
	handler, err := NewMulti(MultiConfig{AllowOpen: true, ReadingState: filepath.Join(t.TempDir(), "reading.json")},
		[]Library{{ID: "manga", Name: "Manga", Kind: "manga", Store: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/readium/manga/" + book.ID + "/"
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}

	manifestResponse := get(base + "manifest.json")
	if manifestResponse.Code != http.StatusOK {
		t.Fatalf("manifest status %d: %s", manifestResponse.Code, manifestResponse.Body.String())
	}
	if got := manifestResponse.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/webpub+json") {
		t.Fatalf("manifest content type %q", got)
	}
	var manifest struct {
		Metadata struct {
			Title              string `json:"title"`
			ReadingProgression string `json:"readingProgression"`
			ConformsTo         string `json:"conformsTo"`
			Presentation       struct {
				Layout string `json:"layout"`
			} `json:"presentation"`
		} `json:"metadata"`
		ReadingOrder []struct {
			Href string `json:"href"`
			Type string `json:"type"`
		} `json:"readingOrder"`
		Links []struct {
			Href string   `json:"href"`
			Rel  []string `json:"rel"`
		} `json:"links"`
	}
	if err := json.Unmarshal(manifestResponse.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.ReadingOrder) != 2 {
		t.Fatalf("readingOrder length %d: %s", len(manifest.ReadingOrder), manifestResponse.Body.String())
	}
	for _, link := range manifest.ReadingOrder {
		if link.Type != "application/xhtml+xml" || link.Href == "" {
			t.Fatalf("readingOrder link %+v", link)
		}
	}
	if manifest.Metadata.Title != book.Title || manifest.Metadata.Presentation.Layout != "fixed" || manifest.Metadata.ReadingProgression != "rtl" || manifest.Metadata.ConformsTo == "" {
		t.Fatalf("manifest metadata %+v", manifest.Metadata)
	}
	var selfLink, positionsLink bool
	for _, link := range manifest.Links {
		for _, rel := range link.Rel {
			selfLink = selfLink || (link.Href == "manifest.json" && rel == "self")
			positionsLink = positionsLink || (link.Href == "positions.json" && rel == "http://readium.org/positions")
		}
	}
	if !selfLink || !positionsLink {
		t.Fatalf("manifest links %+v", manifest.Links)
	}

	positionsResponse := get(base + "positions.json")
	if positionsResponse.Code != http.StatusOK {
		t.Fatalf("positions status %d", positionsResponse.Code)
	}
	if got := positionsResponse.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/vnd.readium.position-list+json") {
		t.Fatalf("positions content type %q", got)
	}
	var positions struct {
		Total     int              `json:"total"`
		Positions []map[string]any `json:"positions"`
	}
	if err := json.Unmarshal(positionsResponse.Body.Bytes(), &positions); err != nil {
		t.Fatal(err)
	}
	if positions.Total != 2 || len(positions.Positions) != 2 {
		t.Fatalf("positions %+v", positions)
	}

	pagePath := base + manifest.ReadingOrder[0].Href
	pageResponse := get(pagePath)
	if pageResponse.Code != http.StatusOK {
		t.Fatalf("page status %d: %s", pageResponse.Code, pageResponse.Body.String())
	}
	if got := pageResponse.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/xhtml+xml") {
		t.Fatalf("page content type %q", got)
	}
	policy := pageResponse.Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "sandbox") || !strings.Contains(policy, "script-src 'none'") {
		t.Fatalf("page policy %q does not keep scripts from running", policy)
	}
	source := regexp.MustCompile(`(?is)<img\b[^>]*\bsrc="([^"]+)"`).FindStringSubmatch(pageResponse.Body.String())
	if len(source) != 2 {
		t.Fatalf("page has no img src: %s", pageResponse.Body.String())
	}
	pageURL, err := url.Parse(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	imageReference, err := url.Parse(source[1])
	if err != nil {
		t.Fatal(err)
	}
	imagePath := pageURL.ResolveReference(imageReference).EscapedPath()
	if !strings.HasPrefix(imagePath, base) {
		t.Fatalf("image URL %q does not resolve under %q", imagePath, base)
	}
	imageResponse := get(imagePath)
	if imageResponse.Code != http.StatusOK {
		t.Fatalf("image status %d: %s", imageResponse.Code, imageResponse.Body.String())
	}
	if got := imageResponse.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("image content type %q", got)
	}
	if got := imageResponse.Header().Get("Content-Security-Policy"); got != readiumEntryPolicy {
		t.Fatalf("image policy %q", got)
	}
	if !bytes.Equal(imageResponse.Body.Bytes(), first) {
		t.Fatalf("image bytes %q, want %q", imageResponse.Body.Bytes(), first)
	}
}
