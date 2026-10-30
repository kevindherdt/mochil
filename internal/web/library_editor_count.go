package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"opdshelf/internal/bookstats"
	"opdshelf/internal/catalog"
	"opdshelf/internal/jobs"
)

func bookStatsKey(library string) string { return "book-stats:" + library }

// editorCounts is what the editor shows in the Words and Pages columns: the stored count if the book's file has not
// changed since, or the page count a comic archive carries itself.
func (m *multiServer) editorCounts(library string, book catalog.Book) (bookstats.Stats, bool) {
	if m.bookStats != nil {
		if stats, ok := m.bookStats.Get(library, book.ID, book.Size, book.Modified); ok {
			return stats, true
		}
	}
	if book.PageCount > 0 {
		return bookstats.Stats{Pages: book.PageCount}, true
	}
	return bookstats.Stats{}, false
}

// countBook measures one book's file. A book that cannot be counted (a format with nothing to count, a file that
// will not open) is skipped and reported, never fatal to the rest.
func countBook(ctx context.Context, lib Library, book catalog.Book) (bookstats.Stats, error) {
	acquired, err := lib.Store.Acquire(ctx, book)
	if err != nil {
		return bookstats.Stats{}, err
	}
	if acquired.Reader == nil {
		return bookstats.Stats{}, errors.New("this book's file is not available to read")
	}
	defer acquired.Reader.Close()
	return bookstats.Count(acquired.Reader, book.Format, book.PageCount)
}

// editorCount starts counting words and pages for some books (or the whole library) in the background, and reports
// how far it has got. Counting reads every file, so it runs once and the numbers are kept.
func (m *multiServer) editorCount(w http.ResponseWriter, r *http.Request) {
	if m.bookStats == nil || m.backgroundJobs == nil {
		http.Error(w, "Counting is not available right now.", http.StatusServiceUnavailable)
		return
	}
	if m.stopEditorJob(w, r, bookStatsKey) {
		return
	}
	if r.Method == http.MethodGet {
		library := r.URL.Query().Get("library")
		state, found := m.backgroundJobs.State(bookStatsKey(library))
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
		Recount bool     `json:"recount"`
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
	store := m.bookStats
	err := m.backgroundJobs.Submit(bookStatsKey(lib.ID), func(ctx context.Context) error {
		total := int64(len(books))
		skipped := 0
		for index, book := range books {
			if ctx.Err() != nil {
				break
			}
			jobs.Report(ctx, int64(index), total, "Counting words and pages")
			if !req.Recount {
				if _, have := store.Get(lib.ID, book.ID, book.Size, book.Modified); have {
					continue
				}
			}
			stats, err := countBook(ctx, lib, book)
			if err != nil {
				skipped++
				continue
			}
			store.Put(lib.ID, book.ID, book.Size, book.Modified, stats)
			if index%50 == 49 {
				_ = store.Save()
			}
		}
		if err := store.Save(); err != nil {
			return errors.New("the counts could not be saved")
		}
		message := "Counted " + strconv.Itoa(len(books)-skipped) + " books"
		if skipped > 0 {
			message += "; " + strconv.Itoa(skipped) + " could not be read or have nothing to count"
		}
		jobs.Report(ctx, total, total, message)
		return nil
	})
	if errors.Is(err, jobs.ErrDuplicate) {
		http.Error(w, "Counting is already running for this library.", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "Counting is not available right now.", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"books": len(books)})
}
