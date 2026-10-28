package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"opdshelf/internal/enrichment"
	"opdshelf/internal/reading"
	"opdshelf/internal/statefile"
)

// hardcoverLinkStore remembers which Hardcover book a library book is, for the ones the sync could not match by
// name. It is a plain list of pairs the reader chose, kept next to the other state files.
type hardcoverLinkStore struct {
	path string
	mu   sync.RWMutex
	ids  map[string]string // "library/book" -> Hardcover book id
}

func linkKey(libraryID, bookID string) string { return libraryID + "\x00" + bookID }

func openHardcoverLinks(path string) (*hardcoverLinkStore, error) {
	store := &hardcoverLinkStore{path: path, ids: map[string]string{}}
	if path == "" {
		return store, nil
	}
	var stored struct {
		Links map[string]string `json:"links"`
	}
	if err := statefile.DecodeJSON(path, 1<<20, &stored); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for key, id := range stored.Links {
		store.ids[key] = id
	}
	return store, nil
}

func (s *hardcoverLinkStore) get(libraryID, bookID string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.ids[linkKey(libraryID, bookID)]
	return id, ok
}

func (s *hardcoverLinkStore) set(libraryID, bookID, hardcoverID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, had := s.ids[linkKey(libraryID, bookID)]
	s.ids[linkKey(libraryID, bookID)] = hardcoverID
	if err := s.saveLocked(); err != nil {
		if had {
			s.ids[linkKey(libraryID, bookID)] = previous
		} else {
			delete(s.ids, linkKey(libraryID, bookID))
		}
		return err
	}
	return nil
}

func (s *hardcoverLinkStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(map[string]any{"links": s.ids}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".hardcover-links-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Chmod(0o600)
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.path)
}

// hardcoverSkipped lists the books the sync could not match lately, so the reader can link them by hand.
type hardcoverSkipped struct {
	mu    sync.Mutex
	items []skippedBook
}

type skippedBook struct {
	Library string   `json:"library"`
	Book    string   `json:"book"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	At      int64    `json:"at"`
}

const maximumSkippedBooks = 30

func (s *hardcoverSkipped) add(item skippedBook) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(item.Library, item.Book)
	s.items = append([]skippedBook{item}, s.items...)
	if len(s.items) > maximumSkippedBooks {
		s.items = s.items[:maximumSkippedBooks]
	}
}

func (s *hardcoverSkipped) remove(libraryID, bookID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(libraryID, bookID)
}

func (s *hardcoverSkipped) removeLocked(libraryID, bookID string) {
	for i, existing := range s.items {
		if existing.Library == libraryID && existing.Book == bookID {
			s.items = append(s.items[:i:i], s.items[i+1:]...)
			return
		}
	}
}

func (s *hardcoverSkipped) list() []skippedBook {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]skippedBook{}, s.items...)
}

// apiHardcover serves the "link a skipped book" screen: /api/metadata/hardcover/{skipped,search,link}. It lives under
// /api/metadata/, so only administrators reach it.
func (m *multiServer) apiHardcover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch strings.TrimPrefix(r.URL.Path, "/api/metadata/hardcover/") {
	case "skipped":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		items := m.hardcoverSkipped.list()
		writeJSON(w, http.StatusOK, map[string]any{"enabled": m.hardcoverEnqueue != nil, "items": items})
	case "search":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" || len(query) > 300 {
			http.Error(w, "Enter a title to look for", http.StatusBadRequest)
			return
		}
		results, err := m.hardcover.Search(r.Context(), enrichment.Query{Title: query})
		if err != nil {
			status, message := providerConnectionError(err)
			http.Error(w, message, status)
			return
		}
		if results == nil {
			results = []enrichment.Suggestion{}
		}
		writeJSON(w, http.StatusOK, results)
	case "link":
		m.apiHardcoverLink(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (m *multiServer) apiHardcoverLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Library    string `json:"library"`
		Book       string `json:"book"`
		ProviderID string `json:"provider_id"`
	}
	if err := decodeJSONRequest(w, r, 4<<10, &input, true); err != nil || m.hardcoverLinks == nil || m.hardcoverEnqueue == nil {
		http.Error(w, "Invalid Hardcover link", http.StatusBadRequest)
		return
	}
	for _, digit := range input.ProviderID {
		if digit < '0' || digit > '9' {
			http.Error(w, "Invalid Hardcover link", http.StatusBadRequest)
			return
		}
	}
	lib, book, ok := m.findBook(input.Library + "/" + input.Book)
	if input.ProviderID == "" || len(input.ProviderID) > 12 || !ok || !publicationKind(lib.Kind) {
		http.Error(w, "Invalid Hardcover link", http.StatusBadRequest)
		return
	}
	if err := m.hardcoverLinks.set(lib.ID, book.ID, input.ProviderID); err != nil {
		http.Error(w, "The link could not be saved", http.StatusInternalServerError)
		return
	}
	m.hardcoverSkipped.remove(lib.ID, book.ID)
	// Send the book's current state now, so it does not wait for the next page turn.
	account := m.readingAccount(r)
	if position, found := m.reading.Get(account, lib.ID, book.ID); found && position.Fraction > 0 {
		event := reading.Reading
		if position.Finished {
			event = reading.Finished
		}
		m.hardcoverEnqueue(hardcoverJob{account: account, event: event, library: lib.ID, book: book.ID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"linked": true, "url": "https://hardcover.app/books/" + url.PathEscape(input.ProviderID), "at": time.Now().Unix()})
}
