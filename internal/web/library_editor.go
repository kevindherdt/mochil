package web

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"opdshelf/internal/catalog"
)

const (
	editorMaximumBody   = 1 << 20
	editorMaximumPage   = 200
	editorMaximumEdits  = 2000
	editorUndoRemembers = 20
)

// editorUndo keeps the last few batches so a bulk edit can be taken back. It lives in memory: after a restart the
// batch can no longer be undone, but each book can still be reset to its files.
type editorUndo struct {
	mu    sync.Mutex
	order []string
	undo  map[string]func() error
}

func (u *editorUndo) remember(undo func() error) string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	token := hex.EncodeToString(raw)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.undo == nil {
		u.undo = map[string]func() error{}
	}
	u.undo[token] = undo
	u.order = append(u.order, token)
	for len(u.order) > editorUndoRemembers {
		delete(u.undo, u.order[0])
		u.order = u.order[1:]
	}
	return token
}

func (u *editorUndo) take(token string) (func() error, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	// An undo restores the state as it was before its batch, so only the newest batch can be taken back safely.
	if len(u.order) == 0 || u.order[len(u.order)-1] != token {
		return nil, false
	}
	undo := u.undo[token]
	delete(u.undo, token)
	u.order = u.order[:len(u.order)-1]
	return undo, true
}

type editorRow struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Series      string   `json:"series"`
	SeriesIndex *float64 `json:"series_index"`
	Format      string   `json:"format"`
	Path        string   `json:"path"`
	Edited      bool     `json:"edited"`
	Issues      []string `json:"issues,omitempty"`
}

// editorIssues names what a person should look at on each book. Duplicates need the whole library, so they are found
// first.
func editorIssues(books []catalog.Book) map[string][]string {
	issues := map[string][]string{}
	seen := map[string][]string{}
	for _, book := range books {
		if book.Series != "" && book.SeriesIndex != nil {
			key := strings.ToLower(book.Series) + "\x00" + strconv.FormatFloat(*book.SeriesIndex, 'f', -1, 64)
			seen[key] = append(seen[key], book.ID)
		}
	}
	for _, ids := range seen {
		if len(ids) > 1 {
			for _, id := range ids {
				issues[id] = append(issues[id], "duplicate")
			}
		}
	}
	for _, book := range books {
		if len(book.Authors) == 0 || strings.EqualFold(strings.TrimSpace(book.Authors[0]), "unknown") {
			issues[book.ID] = append(issues[book.ID], "no_author")
		}
		if book.Series != "" && book.SeriesIndex == nil {
			issues[book.ID] = append(issues[book.ID], "no_number")
		}
		if strings.Contains(strings.ToLower(book.Title), "side stor") {
			issues[book.ID] = append(issues[book.ID], "side_story")
		}
	}
	return issues
}

func editorMatches(row editorRow, filter, query string) bool {
	switch filter {
	case "", "all":
	case "issues":
		var real bool
		for _, issue := range row.Issues {
			real = real || issue != "side_story"
		}
		if !real {
			return false
		}
	case "edited":
		if !row.Edited {
			return false
		}
	default:
		found := false
		for _, issue := range row.Issues {
			found = found || issue == filter
		}
		if !found {
			return false
		}
	}
	if query == "" {
		return true
	}
	haystack := strings.ToLower(row.Title + " " + strings.Join(row.Authors, " ") + " " + row.Series + " " + row.Path)
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

func (m *multiServer) apiEditor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch strings.TrimPrefix(r.URL.Path, "/api/metadata/editor/") {
	case "books":
		m.editorBooks(w, r)
	case "edit":
		m.editorEdit(w, r)
	case "undo":
		m.editorUndoRequest(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (m *multiServer) editorLibrary(w http.ResponseWriter, id string) (Library, bool) {
	lib, ok := m.library(id)
	if !ok || lib.Store == nil || !publicationKind(lib.Kind) {
		http.Error(w, "That library has no books to edit.", http.StatusNotFound)
		return Library{}, false
	}
	if m.metadataOverrides == nil {
		http.Error(w, "Edits cannot be saved right now.", http.StatusServiceUnavailable)
		return Library{}, false
	}
	return lib, true
}

func (m *multiServer) editorBooks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	lib, ok := m.editorLibrary(w, query.Get("library"))
	if !ok {
		return
	}
	books := lib.Store.Books()
	issues := editorIssues(books)
	rows := make([]editorRow, 0, len(books))
	counts := map[string]int{}
	filter, search := query.Get("filter"), strings.TrimSpace(query.Get("q"))
	for _, book := range books {
		_, edited := m.metadataOverrides.Get(lib.ID, book.ID)
		row := editorRow{ID: book.ID, Title: book.Title, Authors: append([]string{}, book.Authors...), Series: book.Series, SeriesIndex: book.SeriesIndex, Format: book.Format, Path: book.Path, Edited: edited, Issues: issues[book.ID]}
		for _, issue := range row.Issues {
			counts[issue]++
		}
		if edited {
			counts["edited"]++
		}
		if editorMatches(row, filter, search) {
			rows = append(rows, row)
		}
	}
	sortEditorRows(rows, query.Get("sort"), query.Get("dir") == "desc")
	offset, _ := strconv.Atoi(query.Get("offset"))
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 || limit > editorMaximumPage {
		limit = 100
	}
	if offset < 0 || offset > len(rows) {
		offset = len(rows)
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": len(rows), "library_total": len(books), "counts": counts, "items": rows[offset:end]})
}

type editorEditRequest struct {
	Library string `json:"library"`
	// Changes maps book id to field to new value. An empty value resets that field to what the files say.
	Changes map[string]map[string]string `json:"changes"`
	// Reset forgets every edit of these books.
	Reset   []string `json:"reset"`
	Preview bool     `json:"preview"`
}

type editorChange struct {
	Book  string `json:"book"`
	Title string `json:"title"`
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

func editorValue(book catalog.Book, field string) string {
	switch field {
	case "title":
		return book.Title
	case "authors":
		return strings.Join(book.Authors, " & ")
	case "series":
		return book.Series
	case "series_index":
		if book.SeriesIndex != nil {
			return strconv.FormatFloat(*book.SeriesIndex, 'f', -1, 64)
		}
	}
	return ""
}

func (m *multiServer) editorEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req editorEditRequest
	if err := decodeJSONRequest(w, r, editorMaximumBody, &req, true); err != nil {
		http.Error(w, "The request could not be read.", http.StatusBadRequest)
		return
	}
	lib, ok := m.editorLibrary(w, req.Library)
	if !ok {
		return
	}
	if len(req.Changes)+len(req.Reset) == 0 || len(req.Changes)+len(req.Reset) > editorMaximumEdits {
		http.Error(w, fmt.Sprintf("Edit between 1 and %d books at a time.", editorMaximumEdits), http.StatusBadRequest)
		return
	}
	apply := map[string]map[string]string{}
	resets := map[string][]string{}
	var preview []editorChange
	for id, fields := range req.Changes {
		book, found := lib.Store.Book(id)
		if !found {
			http.Error(w, "A book in the request is not in this library.", http.StatusBadRequest)
			return
		}
		for field, value := range fields {
			if field != "title" && field != "authors" && field != "series" && field != "series_index" {
				http.Error(w, "That field cannot be edited.", http.StatusBadRequest)
				return
			}
			value = strings.TrimSpace(value)
			if field == "series_index" && value != "" {
				if number, err := strconv.ParseFloat(value, 64); err != nil || number <= 0 {
					http.Error(w, "A volume number must be a positive number.", http.StatusBadRequest)
					return
				}
			}
			if field == "title" && value == "" {
				http.Error(w, "A title cannot be empty.", http.StatusBadRequest)
				return
			}
			if value == "" {
				resets[id] = append(resets[id], field)
			} else {
				if apply[id] == nil {
					apply[id] = map[string]string{}
				}
				apply[id][field] = value
			}
			preview = append(preview, editorChange{Book: id, Title: book.Title, Field: field, From: editorValue(book, field), To: value})
		}
	}
	for _, id := range req.Reset {
		book, found := lib.Store.Book(id)
		if !found {
			http.Error(w, "A book in the request is not in this library.", http.StatusBadRequest)
			return
		}
		preview = append(preview, editorChange{Book: id, Title: book.Title, Field: "all", From: "edited", To: "from the files"})
	}
	sort.SliceStable(preview, func(i, j int) bool { return preview[i].Book < preview[j].Book })
	if req.Preview {
		writeJSON(w, http.StatusOK, map[string]any{"changes": preview})
		return
	}
	m.metadataApplyMu.Lock()
	defer m.metadataApplyMu.Unlock()
	var undos []func() error
	rollback := func(cause error) {
		for i := len(undos) - 1; i >= 0; i-- {
			_ = undos[i]()
		}
		http.Error(w, cause.Error(), http.StatusInternalServerError)
	}
	if len(apply) > 0 {
		undo, err := m.metadataOverrides.ApplyWithUndo(lib.ID, apply)
		if err != nil {
			rollback(err)
			return
		}
		undos = append(undos, undo)
	}
	for id, fields := range resets {
		undo, err := m.metadataOverrides.Reset(lib.ID, id, fields...)
		if err != nil {
			rollback(err)
			return
		}
		undos = append(undos, undo)
	}
	for _, id := range req.Reset {
		undo, err := m.metadataOverrides.Reset(lib.ID, id)
		if err != nil {
			rollback(err)
			return
		}
		undos = append(undos, undo)
	}
	token := m.editorUndo.remember(func() error {
		var failure error
		for i := len(undos) - 1; i >= 0; i-- {
			if err := undos[i](); err != nil {
				failure = errors.Join(failure, err)
			}
		}
		return failure
	})
	writeJSON(w, http.StatusOK, map[string]any{"changed": len(preview), "undo": token})
}

func (m *multiServer) editorUndoRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSONRequest(w, r, 4096, &req, true); err != nil {
		http.Error(w, "The request could not be read.", http.StatusBadRequest)
		return
	}
	undo, ok := m.editorUndo.take(req.Token)
	if !ok {
		http.Error(w, "That change can no longer be undone.", http.StatusGone)
		return
	}
	m.metadataApplyMu.Lock()
	defer m.metadataApplyMu.Unlock()
	if err := undo(); err != nil {
		http.Error(w, "The change could not be undone.", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"undone": true})
}

// sortEditorRows orders the list by a column; every order falls back to series, number and title so that equal values
// keep a steady, readable order. Books without a series or number sort last when ascending.
func sortEditorRows(rows []editorRow, column string, descending bool) {
	text := func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }
	emptyLast := func(a, b string) int {
		switch {
		case a == "" && b != "":
			return 1
		case a != "" && b == "":
			return -1
		}
		return text(a, b)
	}
	number := func(a, b *float64) int {
		switch {
		case a == nil && b != nil:
			return 1
		case a != nil && b == nil:
			return -1
		case a == nil || *a == *b:
			return 0
		case *a < *b:
			return -1
		}
		return 1
	}
	author := func(r editorRow) string {
		if len(r.Authors) == 0 {
			return ""
		}
		return r.Authors[0]
	}
	bySeries := func(a, b editorRow) int {
		if c := emptyLast(a.Series, b.Series); c != 0 {
			return c
		}
		if c := number(a.SeriesIndex, b.SeriesIndex); c != 0 {
			return c
		}
		return text(a.Title, b.Title)
	}
	compare := func(a, b editorRow) int {
		switch column {
		case "title":
			if c := text(a.Title, b.Title); c != 0 {
				return c
			}
		case "author":
			if c := emptyLast(author(a), author(b)); c != 0 {
				return c
			}
		case "number":
			if c := number(a.SeriesIndex, b.SeriesIndex); c != 0 {
				return c
			}
		case "format":
			if c := text(a.Format, b.Format); c != 0 {
				return c
			}
		}
		return bySeries(a, b)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if descending {
			return compare(rows[i], rows[j]) > 0
		}
		return compare(rows[i], rows[j]) < 0
	})
}
