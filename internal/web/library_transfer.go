package web

import (
	"fmt"
	"net/http"

	"opdshelf/internal/catalog"
	"opdshelf/internal/transfer"
)

const transferMaximumBooks = 500

type transferRequest struct {
	Library string   `json:"library"`
	To      string   `json:"to"`
	IDs     []string `json:"ids"`
	Mode    string   `json:"mode"` // "move" or "copy"
	Preview bool     `json:"preview"`
}

type transferRow struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	Reason string `json:"reason,omitempty"`
}

// editorTransfer moves or copies books from one folder library to another. The book keeps its path, so its place in
// the other library is predictable; edits, custom columns and (for a move) everyone's reading place go with it. With
// preview it only says what would happen. Otherwise it does it, and the answer carries a token to undo it.
func (m *multiServer) editorTransfer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input transferRequest
	if err := decodeJSONRequest(w, r, editorMaximumBody, &input, true); err != nil {
		http.Error(w, "The request could not be read.", http.StatusBadRequest)
		return
	}
	if len(input.IDs) == 0 || len(input.IDs) > transferMaximumBooks || (input.Mode != "move" && input.Mode != "copy") {
		http.Error(w, fmt.Sprintf("Choose between 1 and %d books, and move or copy.", transferMaximumBooks), http.StatusBadRequest)
		return
	}
	from, ok := m.editorLibrary(w, input.Library)
	if !ok {
		return
	}
	to, found := m.library(input.To)
	if !found || input.To == input.Library || !importable(from) || !importable(to) {
		http.Error(w, "Books can only go to a different library that is an ordinary folder of books.", http.StatusBadRequest)
		return
	}
	mover, err := transfer.New(from.SourcePath, to.SourcePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	byID := map[string]catalog.Book{}
	for _, book := range from.Store.Books() {
		byID[book.ID] = book
	}
	entries := make([]transfer.Entry, 0, len(input.IDs))
	rows := make([]transferRow, 0, len(input.IDs))
	ids := make(map[string]string, len(input.IDs))
	for _, id := range input.IDs {
		book, exists := byID[id]
		if !exists {
			http.Error(w, "A chosen book is no longer in the library.", http.StatusNotFound)
			return
		}
		entries = append(entries, transfer.Entry{Source: book.Path, Target: book.Path})
		rows = append(rows, transferRow{ID: id, Title: book.Title, Path: book.Path})
		ids[id] = catalog.BookID(book.Path)
	}
	blocked := 0
	for i, problem := range mover.Check(entries) {
		rows[i].Reason = problem.Reason
		if problem.Reason != "" {
			blocked++
		}
	}
	if input.Preview || blocked > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"books": rows, "ready": len(rows) - blocked, "blocked": blocked, "to": to.Name})
		return
	}
	m.metadataApplyMu.Lock()
	defer m.metadataApplyMu.Unlock()
	move := input.Mode == "move"
	done, err := mover.Run(entries, move)
	if err != nil {
		_ = mover.Undo(done, move)
		http.Error(w, "Nothing was changed: "+err.Error(), http.StatusConflict)
		return
	}
	undos := []func() error{func() error { return mover.Undo(done, move) }}
	if undo, err := m.metadataOverrides.Transfer(from.ID, to.ID, ids, move); err == nil {
		undos = append(undos, undo)
	}
	if m.customColumns != nil {
		carried, cleared := map[string]map[string]string{}, map[string]map[string]string{}
		for oldID, values := range m.customColumns.Library(from.ID) {
			if newID, moving := ids[oldID]; moving {
				carried[newID] = values
				cleared[oldID] = map[string]string{}
				for column := range values {
					cleared[oldID][column] = ""
				}
			}
		}
		if len(carried) > 0 {
			if undo, err := m.customColumns.Set(to.ID, carried); err == nil {
				undos = append(undos, undo)
			}
			if move {
				if undo, err := m.customColumns.Set(from.ID, cleared); err == nil {
					undos = append(undos, undo)
				}
			}
		}
	}
	if move && m.reading != nil {
		if undo, err := m.reading.Transfer(from.ID, to.ID, ids); err == nil {
			undos = append(undos, undo)
		}
	}
	token := m.editorUndo.remember(func() error {
		var first error
		for i := len(undos) - 1; i >= 0; i-- {
			if err := undos[i](); err != nil && first == nil {
				first = err
			}
		}
		return first
	})
	writeJSON(w, http.StatusOK, map[string]any{"done": len(entries), "mode": input.Mode, "to": to.Name, "token": token, "rescan": []string{from.ID, to.ID}})
}

// transferTargets lists the libraries books from this one can be moved or copied to: other ordinary folders of books.
func (m *multiServer) transferTargets(from Library) []importDestination {
	out := []importDestination{}
	if !importable(from) {
		return out
	}
	for _, lib := range m.libraries {
		if lib.ID != from.ID && importable(lib) {
			out = append(out, importDestination{ID: lib.ID, Name: lib.Name})
		}
	}
	return out
}
