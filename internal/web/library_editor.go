package web

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"opdshelf/internal/catalog"
	"opdshelf/internal/customcolumns"
	"opdshelf/internal/enrichment"
	"opdshelf/internal/ingest"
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
	Tags        []string `json:"tags"`
	Publisher   string   `json:"publisher"`
	Published   string   `json:"published"`
	Language    string   `json:"language"`
	Rating      float64  `json:"rating"` // stars, 0 to 5
	Description string   `json:"description"`
	Identifiers string   `json:"identifiers"` // "isbn:978..., hardcover:dune"
	TitleSort   string   `json:"title_sort"`
	AuthorSort  string   `json:"author_sort"`
	Path        string   `json:"path"`
	Edited      bool     `json:"edited"`
	Issues      []string `json:"issues,omitempty"`
	// Custom holds this book's values in the added columns; Progress is the signed-in person's reading, 0 to 1.
	Custom   map[string]string `json:"custom,omitempty"`
	Progress float64           `json:"progress"`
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
	case "import":
		m.editorImport(w, r)
	case "match":
		m.editorMatch(w, r)
	case "columns":
		m.editorColumnsRequest(w, r)
	case "import-library":
		m.editorImportLibrary(w, r)
	case "import-names":
		m.editorImportNames(w, r)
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
	custom := map[string]map[string]string{}
	if m.customColumns != nil {
		custom = m.customColumns.Library(lib.ID)
	}
	account := m.readingAccount(r)
	rows := make([]editorRow, 0, len(books))
	counts := map[string]int{}
	filter, search := query.Get("filter"), strings.TrimSpace(query.Get("q"))
	for _, book := range books {
		_, edited := m.metadataOverrides.Get(lib.ID, book.ID)
		row := editorRow{ID: book.ID, Title: book.Title, Authors: append([]string{}, book.Authors...), Series: book.Series, SeriesIndex: book.SeriesIndex, Format: book.Format, Tags: append([]string{}, book.Tags...), Publisher: book.Publisher, Published: book.Published, Language: book.Language,
			Rating: float64(book.Rating) / 2, Description: book.Description, Identifiers: editorIdentifiers(book.Identifiers), TitleSort: book.TitleSort, AuthorSort: strings.Join(book.AuthorSort, " & "),
			Path: book.Path, Edited: edited, Issues: issues[book.ID], Custom: custom[book.ID]}
		if m.reading != nil {
			if position, found := m.reading.Get(account, lib.ID, book.ID); found {
				row.Progress = position.Fraction
				if position.Finished {
					row.Progress = 1
				}
			}
		}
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
	writeJSON(w, http.StatusOK, map[string]any{"total": len(rows), "library_total": len(books), "counts": counts, "items": rows[offset:end], "columns": m.editorColumns()})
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

// editorFields are the book fields an edit may change, in the order the editor lists them.
var editorFields = map[string]bool{"title": true, "authors": true, "series": true, "series_index": true, "tags": true, "publisher": true, "published": true,
	"language": true, "rating": true, "description": true, "identifiers": true, "title_sort": true, "author_sort": true}

func editorIdentifiers(identifiers map[string]string) string {
	schemes := make([]string, 0, len(identifiers))
	for scheme := range identifiers {
		schemes = append(schemes, scheme)
	}
	sort.Strings(schemes)
	parts := make([]string, 0, len(schemes))
	for _, scheme := range schemes {
		parts = append(parts, scheme+":"+identifiers[scheme])
	}
	return strings.Join(parts, ", ")
}

func editorValue(book catalog.Book, field string) string {
	switch field {
	case "tags":
		return strings.Join(book.Tags, ", ")
	case "publisher":
		return book.Publisher
	case "published":
		return book.Published
	case "language":
		return book.Language
	case "rating":
		if book.Rating > 0 {
			return strconv.FormatFloat(float64(book.Rating)/2, 'f', -1, 64)
		}
	case "description":
		return book.Description
	case "identifiers":
		return editorIdentifiers(book.Identifiers)
	case "title_sort":
		return book.TitleSort
	case "author_sort":
		return strings.Join(book.AuthorSort, " & ")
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
	customApply := map[string]map[string]string{}
	resets := map[string][]string{}
	definitions := map[string]customcolumns.Column{}
	for _, column := range m.editorColumns() {
		definitions[column.ID] = column
	}
	currentCustom := map[string]map[string]string{}
	if m.customColumns != nil {
		currentCustom = m.customColumns.Library(lib.ID)
	}
	var preview []editorChange
	for id, fields := range req.Changes {
		book, found := lib.Store.Book(id)
		if !found {
			http.Error(w, "A book in the request is not in this library.", http.StatusBadRequest)
			return
		}
		for field, value := range fields {
			if strings.HasPrefix(field, "#") {
				column, known := definitions[field]
				normalized, problem := customcolumns.Normalize(column, value)
				if !known || problem != nil {
					message := "That column does not exist."
					if problem != nil {
						message = strings.TrimPrefix(problem.Error(), customcolumns.ErrInvalid.Error()+": ")
					}
					http.Error(w, message, http.StatusBadRequest)
					return
				}
				if customApply[id] == nil {
					customApply[id] = map[string]string{}
				}
				customApply[id][field] = normalized
				preview = append(preview, editorChange{Book: id, Title: book.Title, Field: field, From: currentCustom[id][field], To: normalized})
				continue
			}
			if !editorFields[field] {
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
			if problem := editorFieldProblem(field, value); problem != "" {
				http.Error(w, problem, http.StatusBadRequest)
				return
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
	if len(customApply) > 0 {
		undo, err := m.customColumns.Set(lib.ID, customApply)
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
		if strings.HasPrefix(column, "#") {
			x, y := a.Custom[column], b.Custom[column]
			nx, errX := strconv.ParseFloat(x, 64)
			ny, errY := strconv.ParseFloat(y, 64)
			if errX == nil && errY == nil && nx != ny {
				if nx < ny {
					return -1
				}
				return 1
			}
			if c := emptyLast(x, y); c != 0 {
				return c
			}
			return bySeries(a, b)
		}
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
		case "publisher":
			if c := emptyLast(a.Publisher, b.Publisher); c != 0 {
				return c
			}
		case "published":
			if c := emptyLast(a.Published, b.Published); c != 0 {
				return c
			}
		case "language":
			if c := emptyLast(a.Language, b.Language); c != 0 {
				return c
			}
		case "tags":
			if c := emptyLast(strings.Join(a.Tags, ", "), strings.Join(b.Tags, ", ")); c != 0 {
				return c
			}
		case "progress":
			if a.Progress != b.Progress {
				if a.Progress < b.Progress {
					return -1
				}
				return 1
			}
		case "rating":
			if a.Rating != b.Rating {
				if a.Rating == 0 || b.Rating == 0 {
					return map[bool]int{true: 1, false: -1}[a.Rating == 0]
				}
				if a.Rating < b.Rating {
					return -1
				}
				return 1
			}
		}
		return bySeries(a, b)
	}
	// A book with nothing in the chosen column stays below the others, whichever way the list is sorted.
	empty := func(r editorRow) bool {
		switch column {
		case "author":
			return author(r) == ""
		case "series":
			return r.Series == ""
		case "number":
			return r.SeriesIndex == nil
		case "publisher":
			return r.Publisher == ""
		case "published":
			return r.Published == ""
		case "language":
			return r.Language == ""
		case "tags":
			return len(r.Tags) == 0
		case "rating":
			return r.Rating == 0
		case "progress":
			return r.Progress == 0
		}
		return strings.HasPrefix(column, "#") && r.Custom[column] == ""
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if ei, ej := empty(rows[i]), empty(rows[j]); ei != ej {
			return ej
		}
		if descending {
			return compare(rows[i], rows[j]) > 0
		}
		return compare(rows[i], rows[j]) < 0
	})
}

// editorFieldProblem checks the values the overrides would refuse, so a bad edit is rejected before anything is saved.
func editorFieldProblem(field, value string) string {
	switch field {
	case "rating":
		if value == "" {
			return ""
		}
		if stars, err := strconv.ParseFloat(value, 64); err != nil || stars < 0 || stars > 5 {
			return "A rating is between 0 and 5 stars."
		}
	case "identifiers":
		if value == "" {
			return ""
		}
		for _, part := range strings.Split(value, ",") {
			if scheme, id, ok := strings.Cut(strings.TrimSpace(part), ":"); !ok || strings.TrimSpace(scheme) == "" || strings.TrimSpace(id) == "" || strings.ContainsAny(scheme, " <>&\"'/") {
				return "Identifiers look like isbn:978…, hardcover:dune (separate several with commas)."
			}
		}
	}
	return ""
}

const importScanPages = 60

// editorImport lists the books waiting in the incoming folder, each compared with the library they would join. With a
// status filter it keeps reading pages until it has a full page of matches, so "only new" does not mean fifty requests.
func (m *multiServer) editorImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if m.managedIngest == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "items": []importRow{}})
		return
	}
	query := r.URL.Query()
	naming := query.Get("naming")
	if !ingest.ValidNamingPreset(naming) {
		http.Error(w, "Naming must be default, calibre or kavita", http.StatusBadRequest)
		return
	}
	var books []catalog.Book
	if id := query.Get("library"); id != "" {
		lib, ok := m.library(id)
		if !ok || lib.Store == nil || !publicationKind(lib.Kind) {
			http.Error(w, "That library has no books to compare with.", http.StatusNotFound)
			return
		}
		books = lib.Store.Books()
	}
	wanted := map[string]bool{}
	for _, status := range strings.Split(query.Get("status"), ",") {
		if status = strings.TrimSpace(status); status != "" {
			wanted[status] = true
		}
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 || limit > ingest.MaximumDiscoveryItems {
		limit = ingest.MaximumDiscoveryItems
	}
	folder, ok := m.importFolder(query.Get("into"))
	if !ok {
		http.Error(w, "That is not a library inside the managed folder.", http.StatusNotFound)
		return
	}
	cursor := query.Get("cursor")
	items := make([]importRow, 0, limit)
	scanned := 0
	for page := 0; page < importScanPages && len(items) < limit; page++ {
		found, err := m.managedIngest.DiscoverNamed(r.Context(), ingest.Publication, cursor, ingest.MaximumDiscoveryItems, naming)
		if err != nil {
			http.Error(w, "Could not inspect the incoming folder", http.StatusBadRequest)
			return
		}
		scanned += len(found.Items)
		for _, row := range matchImports(found.Items, books) {
			row.SuggestedTarget = withFolder(folder, row.SuggestedTarget)
			if len(wanted) == 0 || wanted[row.Status] {
				items = append(items, row)
			}
		}
		cursor = found.NextCursor
		if cursor == "" {
			break
		}
	}
	next := cursor
	if len(items) > limit {
		// a page of discovery can overshoot the limit; resume right after the last row that is returned
		next = items[limit-1].SourcePath
		items = items[:limit]
	}
	reply := map[string]any{"enabled": true, "items": items, "next_cursor": next, "scanned": scanned, "managed_directory": m.managedIngest.TargetRoot(), "destinations": m.importDestinations()}
	if library, found := m.libraryHolding(m.managedIngest.TargetRoot()); found {
		reply["managed_library"] = map[string]string{"id": library.ID, "name": library.Name}
	}
	writeJSON(w, http.StatusOK, reply)
}

// editorImportNames works out the managed-library path for books whose fields were edited on the import page, using
// the same layouts as discovery. A book that cannot be named comes back with an empty target.
func (m *multiServer) editorImportNames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Naming string `json:"naming"`
		Into   string `json:"into"`
		Items  []struct {
			SourcePath  string   `json:"source_path"`
			Title       string   `json:"title"`
			Authors     []string `json:"authors"`
			Series      string   `json:"series"`
			SeriesIndex *float64 `json:"series_index"`
		} `json:"items"`
	}
	if decodeJSONRequest(w, r, editorMaximumBody, &input, true) != nil || len(input.Items) == 0 || len(input.Items) > ingest.MaximumDiscoveryItems || !ingest.ValidNamingPreset(input.Naming) {
		http.Error(w, "Send between 1 and 100 books and a known layout.", http.StatusBadRequest)
		return
	}
	folder, known := m.importFolder(input.Into)
	if !known {
		http.Error(w, "That is not a library inside the managed folder.", http.StatusNotFound)
		return
	}
	type named struct {
		SourcePath string `json:"source_path"`
		Target     string `json:"target"`
	}
	out := make([]named, 0, len(input.Items))
	for _, item := range input.Items {
		target, _ := ingest.TargetFor(input.Naming, item.SourcePath, ingest.Proposal{Kind: ingest.Publication, Title: item.Title, Authors: item.Authors, Series: item.Series, SeriesIndex: item.SeriesIndex})
		out = append(out, named{SourcePath: item.SourcePath, Target: withFolder(folder, target)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

type matchCandidate struct {
	enrichment.Suggestion
	Score float64 `json:"score"`
}

// matchScore ranks a candidate against a book: the title counts most, the author confirms it. A book with no known
// author is judged on its title alone, so a missing author does not push every candidate down.
func matchScore(title string, authors []string, candidate enrichment.Suggestion) float64 {
	want, got := importKey(title), importKey(candidate.Title)
	var titleScore float64
	switch {
	case want == "" || got == "":
	case want == got:
		titleScore = 1
	case strings.Contains(got, want) || strings.Contains(want, got):
		titleScore = 0.7
	default:
		titleWords := map[string]bool{}
		for _, word := range strings.Fields(strings.ToLower(title)) {
			titleWords[importKey(word)] = true
		}
		shared, total := 0, len(titleWords)
		for _, word := range strings.Fields(strings.ToLower(candidate.Title)) {
			if key := importKey(word); key != "" && titleWords[key] {
				shared++
			} else {
				total++
			}
		}
		if total > 0 {
			titleScore = 0.6 * float64(shared) / float64(total)
		}
	}
	if len(authors) == 0 {
		return titleScore
	}
	authorScore := 0.0
	for _, author := range authors {
		for _, other := range candidate.Authors {
			if importKey(author) != "" && importKey(author) == importKey(other) {
				authorScore = 1
			}
		}
	}
	return 0.65*titleScore + 0.35*authorScore
}

// editorMatch finds Hardcover candidates for one book, best first. It only reads: the person chooses the candidate and
// which of its fields to take, and those go through the ordinary edit flow so they can be reviewed and undone.
func (m *multiServer) editorMatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.moduleOn("hardcover") || m.hardcover == nil {
		http.Error(w, "Turn on the Hardcover module in Settings to find matches.", http.StatusConflict)
		return
	}
	query := r.URL.Query()
	lib, ok := m.editorLibrary(w, query.Get("library"))
	if !ok {
		return
	}
	book, found := lib.Store.Book(query.Get("book"))
	if !found {
		http.NotFound(w, r)
		return
	}
	title := strings.TrimSpace(query.Get("title"))
	if title == "" {
		title = book.Title
	}
	author := strings.TrimSpace(query.Get("author"))
	authors := book.Authors
	if author != "" {
		authors = []string{author}
	}
	search := enrichment.Query{Title: title}
	if len(authors) > 0 {
		search.Author = authors[0]
	}
	results, err := m.hardcover.Search(r.Context(), search)
	if err == nil && len(results) == 0 && search.Author != "" {
		results, err = m.hardcover.Search(r.Context(), enrichment.Query{Title: title})
	}
	if err != nil {
		status, message := providerConnectionError(err)
		http.Error(w, message, status)
		return
	}
	candidates := make([]matchCandidate, 0, len(results))
	for _, result := range results {
		candidates = append(candidates, matchCandidate{Suggestion: result, Score: matchScore(title, authors, result)})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
	if len(candidates) > 8 {
		candidates = candidates[:8]
	}
	// "clear" means one candidate is well ahead; otherwise the person is asked to pick.
	clear := len(candidates) > 0 && candidates[0].Score >= 0.9 && (len(candidates) == 1 || candidates[0].Score-candidates[1].Score >= 0.2)
	writeJSON(w, http.StatusOK, map[string]any{"title": title, "authors": authors, "candidates": candidates, "clear": clear})
}

func (m *multiServer) editorColumns() []customcolumns.Column {
	if m.customColumns == nil {
		return []customcolumns.Column{}
	}
	return m.customColumns.Columns()
}

// editorColumnsRequest lists, adds and removes the editor's own columns.
func (m *multiServer) editorColumnsRequest(w http.ResponseWriter, r *http.Request) {
	if m.customColumns == nil {
		http.Error(w, "Custom columns cannot be saved right now.", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"columns": m.editorColumns()})
	case http.MethodPost:
		var input struct {
			Label string `json:"label"`
			Type  string `json:"type"`
		}
		if decodeJSONRequest(w, r, 4096, &input, true) != nil {
			http.Error(w, "The request could not be read.", http.StatusBadRequest)
			return
		}
		column, err := m.customColumns.Add(input.Label, input.Type)
		if errors.Is(err, customcolumns.ErrInvalid) {
			http.Error(w, strings.TrimPrefix(err.Error(), customcolumns.ErrInvalid.Error()+": "), http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "The column could not be saved.", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, column)
	case http.MethodDelete:
		err := m.customColumns.Remove(r.URL.Query().Get("id"))
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "The column could not be removed.", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// libraryHolding finds the configured library whose folder contains a path, so the import page can say whether the
// books it copies will show up in BoboBooks.
func (m *multiServer) libraryHolding(path string) (Library, bool) {
	path = filepath.Clean(path)
	for _, lib := range m.libraries {
		if lib.SourcePath == "" || !publicationKind(lib.Kind) {
			continue
		}
		root := filepath.Clean(lib.SourcePath)
		if relative, err := filepath.Rel(root, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return lib, true
		}
	}
	return Library{}, false
}

type importDestination struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder string `json:"folder"` // below the managed folder, slash-separated
}

// importDestinations lists the libraries that live inside the managed folder: books can be imported straight into
// them. Their folder is the part of every saved name before the layout's own path.
func (m *multiServer) importDestinations() []importDestination {
	if m.managedIngest == nil {
		return []importDestination{}
	}
	root := filepath.Clean(m.managedIngest.TargetRoot())
	out := []importDestination{}
	for _, lib := range m.libraries {
		if lib.SourcePath == "" || lib.SourceType != "filesystem" || !publicationKind(lib.Kind) {
			continue
		}
		relative, err := filepath.Rel(root, filepath.Clean(lib.SourcePath))
		if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || strings.HasPrefix(relative, ".ingest") {
			continue
		}
		out = append(out, importDestination{ID: lib.ID, Name: lib.Name, Folder: filepath.ToSlash(relative)})
	}
	return out
}

// importFolder resolves a destination library id to its folder below the managed folder; empty means the managed
// folder itself. An id that is not a destination is an error.
func (m *multiServer) importFolder(id string) (string, bool) {
	if id == "" {
		return "", true
	}
	for _, destination := range m.importDestinations() {
		if destination.ID == id {
			return destination.Folder, true
		}
	}
	return "", false
}

func withFolder(folder, target string) string {
	if folder == "" || target == "" {
		return target
	}
	return folder + "/" + target
}

var importLibraryID = regexp.MustCompile(`[^a-z0-9]+`)

// editorImportLibrary makes a new, empty library inside the managed folder and adds it to the configuration, the same
// way the Settings page does. It takes effect after a restart, like any library change.
func (m *multiServer) editorImportLibrary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if m.managedIngest == nil || !m.settingsService.Available() {
		http.Error(w, "Libraries cannot be added here: managed ingest or the config file is not available.", http.StatusConflict)
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if decodeJSONRequest(w, r, 4096, &input, true) != nil {
		http.Error(w, "The request could not be read.", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(input.Name)
	id := strings.Trim(importLibraryID.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if name == "" || len([]rune(name)) > 60 || id == "" || len(id) > 40 {
		http.Error(w, "Give the library a short name.", http.StatusBadRequest)
		return
	}
	m.metadataApplyMu.Lock()
	defer m.metadataApplyMu.Unlock()
	data, err := m.settingsService.Read()
	if err != nil {
		http.Error(w, "The settings could not be read.", http.StatusInternalServerError)
		return
	}
	var document map[string]any
	if json.Unmarshal(data, &document) != nil {
		http.Error(w, "The settings could not be read.", http.StatusInternalServerError)
		return
	}
	libraries, _ := document["libraries"].([]any)
	for _, existing := range libraries {
		entry, _ := existing.(map[string]any)
		if strings.EqualFold(fmt.Sprint(entry["id"]), id) || strings.EqualFold(fmt.Sprint(entry["name"]), name) {
			http.Error(w, "There is already a library with that name.", http.StatusConflict)
			return
		}
	}
	folder := filepath.Join(m.managedIngest.TargetRoot(), id)
	if err := os.Mkdir(folder, 0o755); err != nil {
		http.Error(w, "That folder already exists in the managed folder, so it was not used.", http.StatusConflict)
		return
	}
	document["libraries"] = append(libraries, map[string]any{
		"id": id, "name": name, "kind": "books",
		"source":            map[string]any{"type": "filesystem", "path": folder},
		"inference":         map[string]any{"filename_author": false, "folder_layout": "auto"},
		"preferred_formats": []string{"epub", "pdf", "mobi", "azw3"},
	})
	updated, err := json.Marshal(document)
	if err == nil {
		_, err = m.settingsService.Update(updated)
	}
	if err != nil {
		_ = os.Remove(folder)
		http.Error(w, "The library could not be added: "+err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": name, "folder": id, "restart_required": true})
}
