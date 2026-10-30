package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"opdshelf/internal/catalog"
	"opdshelf/internal/jobs"
)

func bookCheckKey(library string) string { return "book-check:" + library }

// qualityIssues are the findings of the quality check. They have their own filters and do not count towards "Needs
// review", which is for things that are wrong with a book's catalogue entry.
var qualityIssues = map[string]bool{"no_description": true, "no_isbn": true, "no_cover": true, "unreadable": true}

// quickQualityIssues needs nothing but the catalogue, so it is always on show.
func quickQualityIssues(book catalog.Book) []string {
	var found []string
	if strings.TrimSpace(book.Description) == "" {
		found = append(found, "no_description")
	}
	hasISBN := strings.HasPrefix(strings.ToLower(book.Identifier), "isbn")
	for scheme, value := range book.Identifiers {
		hasISBN = hasISBN || (strings.EqualFold(scheme, "isbn") && strings.TrimSpace(value) != "")
	}
	if !hasISBN {
		found = append(found, "no_isbn")
	}
	return found
}

// checkBook opens one book's file the way a reader would and says what is wrong with it. It only reads.
func checkBook(ctx context.Context, lib Library, book catalog.Book) []string {
	if book.Size == 0 {
		return []string{"unreadable"}
	}
	acquired, err := lib.Store.Acquire(ctx, book)
	if err != nil || acquired.Reader == nil {
		return []string{"unreadable"}
	}
	acquired.Reader.Close()
	// A cover can be looked for in a Calibre folder or an EPUB/CBZ archive; other formats have no place to keep one.
	provider, ranged := catalog.CoverCapability(lib.Store)
	switch format := strings.ToLower(book.Format); {
	case ranged:
		if cover, err := provider.Cover(ctx, book); err != nil || len(cover) == 0 {
			return []string{"no_cover"}
		}
	case format == "epub" || format == "cbz":
		if cover, err := archiveCover(ctx, lib.Store, book); err != nil || len(cover) == 0 {
			return []string{"no_cover"}
		}
	}
	return nil
}

// editorCheck starts the quality check for some books (or the whole library) in the background and reports how far it
// has got, like the word count does.
func (m *multiServer) editorCheck(w http.ResponseWriter, r *http.Request) {
	if m.bookQuality == nil || m.backgroundJobs == nil {
		http.Error(w, "The quality check is not available right now.", http.StatusServiceUnavailable)
		return
	}
	if m.stopEditorJob(w, r, bookCheckKey) {
		return
	}
	if r.Method == http.MethodGet {
		state, found := m.backgroundJobs.State(bookCheckKey(r.URL.Query().Get("library")))
		if !found {
			writeJSON(w, http.StatusOK, map[string]any{"status": "idle"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": state.Status, "current": state.ProgressCurrent, "total": state.ProgressTotal, "message": state.ProgressMessage, "error": state.Error})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Library string   `json:"library"`
		IDs     []string `json:"ids"`
	}
	if err := decodeJSONRequest(w, r, 1<<20, &req, true); err != nil {
		http.Error(w, "The request could not be read.", http.StatusBadRequest)
		return
	}
	lib, ok := m.editorLibrary(w, req.Library)
	if !ok {
		return
	}
	books := lib.Store.Books()
	if len(req.IDs) > 0 {
		wanted := map[string]bool{}
		for _, id := range req.IDs {
			wanted[id] = true
		}
		kept := books[:0:0]
		for _, book := range books {
			if wanted[book.ID] {
				kept = append(kept, book)
			}
		}
		books = kept
	}
	store := m.bookQuality
	err := m.backgroundJobs.Submit(bookCheckKey(lib.ID), func(ctx context.Context) error {
		total := int64(len(books))
		problems := 0
		for index, book := range books {
			if ctx.Err() != nil {
				break
			}
			jobs.Report(ctx, int64(index), total, "Checking books")
			found := checkBook(ctx, lib, book)
			if len(found) > 0 {
				problems++
			}
			store.Put(lib.ID, book.ID, book.Size, book.Modified, found)
			if index%50 == 49 {
				_ = store.Save()
			}
		}
		if err := store.Save(); err != nil {
			return errors.New("the findings could not be saved")
		}
		message := "Checked " + strconv.Itoa(len(books)) + " books"
		if problems > 0 {
			message += "; " + strconv.Itoa(problems) + " with a missing cover or an unreadable file"
		} else {
			message += "; no missing covers or unreadable files"
		}
		jobs.Report(ctx, total, total, message)
		return nil
	})
	if errors.Is(err, jobs.ErrDuplicate) {
		http.Error(w, "The check is already running for this library.", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "The quality check is not available right now.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"books": len(books)})
}
