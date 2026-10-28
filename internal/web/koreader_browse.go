package web

import (
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"opdshelf/internal/catalog"
	catalogquery "opdshelf/internal/query"
)

// The plugin lists a small page at a time: an e-reader on a slow link reads a screenful, not a catalogue.
const (
	koReaderBrowseDefaultLimit = 30
	koReaderBrowseMaxLimit     = 100
)

// koReaderBook is one book as the plugin lists it. Cover images are left out on purpose.
type koReaderBook struct {
	ID          string   `json:"id"`
	Library     string   `json:"library"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Series      string   `json:"series,omitempty"`
	SeriesIndex *float64 `json:"series_index,omitempty"`
	Format      string   `json:"format"`
	Size        int64    `json:"size"`
}

// koReaderGroup is a series, author or collection the plugin can open.
type koReaderGroup struct {
	Name    string `json:"name"`
	Library string `json:"library,omitempty"`
	ID      string `json:"id,omitempty"`
	Count   int    `json:"count"`
}

type koReaderBrowse struct {
	Kind   string          `json:"kind"`
	Total  int             `json:"total"`
	Books  []koReaderBook  `json:"books,omitempty"`
	Groups []koReaderGroup `json:"groups,omitempty"`
}

func koReaderBookOf(libraryID string, book catalog.Book) koReaderBook {
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(book.Path)), ".")
	if format == "" {
		format = strings.ToLower(book.Format)
	}
	authors := book.Authors
	if authors == nil {
		authors = []string{}
	}
	return koReaderBook{ID: book.ID, Library: libraryID, Title: book.Title, Authors: authors, Series: book.Series, SeriesIndex: book.SeriesIndex, Format: format, Size: book.Size}
}

func koReaderPage(r *http.Request) (offset, limit int) {
	limit = koReaderBrowseDefaultLimit
	if value, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && value > 0 {
		limit = min(value, koReaderBrowseMaxLimit)
	}
	if value, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && value > 0 {
		offset = value
	}
	return offset, limit
}

// koReaderBrowseView answers one browse request. Series and author lists keep their natural order (series by volume).
func (m *multiServer) koReaderBrowseView(account string, r *http.Request) (koReaderBrowse, bool) {
	query := r.URL.Query()
	kind := query.Get("kind")
	search := strings.TrimSpace(query.Get("q"))
	offset, limit := koReaderPage(r)
	out := koReaderBrowse{Kind: kind}
	if kind != "" && kind != "books" && kind != "series" && kind != "authors" && kind != "collections" {
		return out, false
	}
	if m.query == nil {
		return out, true
	}
	selectedSeries, selectedAuthor, collection := query.Has("series"), query.Has("author"), query.Get("collection")
	switch {
	case collection != "":
		for _, saved := range m.collections.list(account) {
			if saved.ID != collection {
				continue
			}
			resolved := m.resolveCollection(saved)
			out.Kind, out.Total = "books", len(resolved)
			for _, entry := range resolved[min(offset, len(resolved)):min(offset+limit, len(resolved))] {
				out.Books = append(out.Books, koReaderBookOf(entry.library.ID, entry.book))
			}
			return out, true
		}
		return out, false
	case kind == "collections":
		for _, saved := range m.collections.list(account) {
			if search == "" || strings.Contains(strings.ToLower(saved.Name), strings.ToLower(search)) {
				out.Groups = append(out.Groups, koReaderGroup{Name: saved.Name, ID: saved.ID, Library: saved.LibraryID, Count: len(m.resolveCollection(saved))})
			}
		}
		out.Total = len(out.Groups)
		out.Groups = out.Groups[min(offset, len(out.Groups)):min(offset+limit, len(out.Groups))]
		return out, true
	case (kind == "series" && !selectedSeries) || (kind == "authors" && !selectedAuthor):
		groups := m.koReaderGroups(kind, search)
		out.Total = len(groups)
		out.Groups = groups[min(offset, len(groups)):min(offset+limit, len(groups))]
		return out, true
	}
	request := catalogquery.BooksRequest{LibraryID: query.Get("library"), Query: search, Limit: limit, Offset: offset}
	if selectedSeries {
		name := query.Get("series")
		request.Series = &name
		// A series is read in order, so take all of it and page it ourselves after sorting by volume.
		request.Limit, request.Offset = catalogquery.MaxPageSize, 0
	}
	if selectedAuthor {
		name := query.Get("author")
		request.Author = &name
	}
	result := m.query.Books(request)
	out.Kind, out.Total = "books", result.Total
	items := result.Items
	if selectedSeries {
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i].Book.SeriesIndex, items[j].Book.SeriesIndex
			switch {
			case a == nil || b == nil:
				return a != nil
			default:
				return *a < *b
			}
		})
		items = items[min(offset, len(items)):min(offset+limit, len(items))]
	}
	for _, item := range items {
		out.Books = append(out.Books, koReaderBookOf(item.LibraryID, item.Book))
	}
	return out, true
}

// koReaderGroups lists the series or authors the plugin can open. "Standalone books" and "Unknown author" are
// catch-alls rather than real groups, so they are left out, and the home page counts the same list.
func (m *multiServer) koReaderGroups(kind, search string) []koReaderGroup {
	var groups []koReaderGroup
	for start := 0; ; start += catalogquery.MaxPageSize {
		request := catalogquery.SeriesRequest{Query: search, Limit: catalogquery.MaxPageSize, Offset: start}
		more := false
		if kind == "series" {
			page := m.query.Series(request)
			more = page.HasMore && len(page.Items) > 0
			for _, item := range page.Items {
				if !item.Unsorted {
					groups = append(groups, koReaderGroup{Name: item.Name, Library: item.LibraryID, Count: item.Count})
				}
			}
		} else {
			page := m.query.Authors(request)
			more = page.HasMore && len(page.Items) > 0
			for _, item := range page.Items {
				if !item.Unknown {
					groups = append(groups, koReaderGroup{Name: item.Name, Library: item.LibraryID, Count: item.Count})
				}
			}
		}
		if !more {
			return groups
		}
	}
}

func (m *multiServer) serveKoReaderBrowse(w http.ResponseWriter, r *http.Request, account string) {
	result, ok := m.koReaderBrowseView(account, r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown_view"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

// serveKoReaderDownload sends one book file to a paired device: /api/koreader/v1/download/{library}/{id}.
func (m *multiServer) serveKoReaderDownload(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/koreader/v1/download/"), "/", 2)
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	libraryID, err1 := url.PathUnescape(parts[0])
	bookID, err2 := url.PathUnescape(parts[1])
	library, found := m.library(libraryID)
	if err1 != nil || err2 != nil || !found || library.Store == nil {
		http.NotFound(w, r)
		return
	}
	book, found := library.Store.Book(bookID)
	if !found {
		http.NotFound(w, r)
		return
	}
	acquisition, err := library.Store.Acquire(r.Context(), book)
	if err != nil || acquisition.Reader == nil {
		http.Error(w, "Book is temporarily unavailable", http.StatusBadGateway)
		return
	}
	defer acquisition.Reader.Close()
	mediaType := book.MediaType
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(filepath.Base(book.Path)))
	http.ServeContent(w, r, filepath.Base(book.Path), book.Modified, acquisition.Reader)
}
