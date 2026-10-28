package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"opdshelf/internal/statefile"
)

const overrideFileVersion = 1
const maximumOverrideStateBytes int64 = 64 << 20

type MetadataOverride struct {
	Title       string            `json:"title,omitempty"`
	Authors     []string          `json:"authors,omitempty"`
	Series      string            `json:"series,omitempty"`
	SeriesIndex *float64          `json:"series_index,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Publisher   string            `json:"publisher,omitempty"`
	Published   string            `json:"published,omitempty"`
	Language    string            `json:"language,omitempty"`
	Rating      *int              `json:"rating,omitempty"` // 0 to 10, as Calibre stores it
	Description string            `json:"description,omitempty"`
	Identifiers map[string]string `json:"identifiers,omitempty"`
	TitleSort   string            `json:"title_sort,omitempty"`
	AuthorSort  string            `json:"author_sort,omitempty"`
	ArtworkURL  string            `json:"artwork_url,omitempty"`
	Provider    string            `json:"provider,omitempty"`
	ProviderID  string            `json:"provider_id,omitempty"`
}

func (s *OverrideStore) Get(libraryID, bookID string) (MetadataOverride, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.data.Libraries[libraryID][bookID]
	value.Authors = append([]string(nil), value.Authors...)
	return value, ok
}

func (s *OverrideStore) SetArtwork(libraryID, bookID, artworkURL, provider, providerID string) error {
	if strings.TrimSpace(libraryID) == "" || strings.TrimSpace(bookID) == "" || strings.TrimSpace(artworkURL) == "" || strings.TrimSpace(provider) == "" {
		return errors.New("artwork override is incomplete")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := cloneOverrideLibraries(s.data.Libraries)
	if s.data.Libraries[libraryID] == nil {
		s.data.Libraries[libraryID] = map[string]MetadataOverride{}
	}
	value := s.data.Libraries[libraryID][bookID]
	value.ArtworkURL = strings.TrimSpace(artworkURL)
	value.Provider = strings.TrimSpace(provider)
	value.ProviderID = strings.TrimSpace(providerID)
	s.data.Libraries[libraryID][bookID] = value
	if err := s.saveLocked(); err != nil {
		s.data.Libraries = previous
		return err
	}
	s.generation++
	return nil
}

func (s *OverrideStore) DeleteArtwork(libraryID, bookID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	books := s.data.Libraries[libraryID]
	value, ok := books[bookID]
	if !ok || value.ArtworkURL == "" {
		return nil
	}
	previous := cloneOverrideLibraries(s.data.Libraries)
	value.ArtworkURL, value.Provider, value.ProviderID = "", "", ""
	books[bookID] = value
	if err := s.saveLocked(); err != nil {
		s.data.Libraries = previous
		return err
	}
	s.generation++
	return nil
}

type overrideFile struct {
	Version   int                                    `json:"version"`
	Libraries map[string]map[string]MetadataOverride `json:"libraries"`
}

// OverrideStore owns explicit, reversible catalogue corrections for sources
// that BoboBooks must not modify. It never changes canonical media.
type OverrideStore struct {
	path       string
	mu         sync.RWMutex
	data       overrideFile
	generation uint64
}

func OpenOverrideStore(path string) (*OverrideStore, error) {
	store := &OverrideStore{path: path, data: overrideFile{Version: overrideFileVersion, Libraries: map[string]map[string]MetadataOverride{}}}
	if path == "" {
		return store, nil
	}
	err := statefile.DecodeJSON(path, maximumOverrideStateBytes, &store.data)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("decode metadata overrides: %w", err)
	}
	if store.data.Version != overrideFileVersion {
		return nil, fmt.Errorf("unsupported metadata override version %d", store.data.Version)
	}
	if store.data.Libraries == nil {
		store.data.Libraries = map[string]map[string]MetadataOverride{}
	}
	return store, nil
}

func (s *OverrideStore) Apply(libraryID string, changes map[string]map[string]string) error {
	_, err := s.ApplyWithUndo(libraryID, changes)
	return err
}

// ApplyWithUndo persists a complete batch and returns a compensating action for
// a larger transaction, such as a metadata review job spanning source writes.
func (s *OverrideStore) ApplyWithUndo(libraryID string, changes map[string]map[string]string) (func() error, error) {
	if strings.TrimSpace(libraryID) == "" || len(changes) == 0 {
		return nil, errors.New("metadata overrides require a library and at least one change")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := cloneOverrideLibraries(s.data.Libraries)
	if s.data.Libraries[libraryID] == nil {
		s.data.Libraries[libraryID] = map[string]MetadataOverride{}
	}
	for bookID, fields := range changes {
		if strings.TrimSpace(bookID) == "" {
			s.data.Libraries = previous
			return nil, errors.New("metadata override book ID is empty")
		}
		value := s.data.Libraries[libraryID][bookID]
		for field, raw := range fields {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				s.data.Libraries = previous
				return nil, fmt.Errorf("metadata override %s cannot be empty", field)
			}
			switch field {
			case "title":
				value.Title = raw
			case "authors":
				value.Authors = splitOverrideAuthors(raw)
			case "series":
				value.Series = raw
			case "tags":
				value.Tags = splitOverrideList(raw)
			case "publisher":
				value.Publisher = raw
			case "published":
				value.Published = raw
			case "language":
				value.Language = raw
			case "description":
				value.Description = raw
			case "title_sort":
				value.TitleSort = raw
			case "author_sort":
				value.AuthorSort = raw
			case "rating":
				stars, err := strconv.ParseFloat(raw, 64)
				if err != nil || stars < 0 || stars > 5 || math.IsNaN(stars) {
					s.data.Libraries = previous
					return nil, errors.New("metadata override rating must be between 0 and 5 stars")
				}
				rating := int(math.Round(stars * 2))
				value.Rating = &rating
			case "identifiers":
				identifiers, err := parseOverrideIdentifiers(raw)
				if err != nil {
					s.data.Libraries = previous
					return nil, err
				}
				value.Identifiers = identifiers
			case "series_index":
				number, err := strconv.ParseFloat(raw, 64)
				if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
					s.data.Libraries = previous
					return nil, errors.New("metadata override volume number is invalid")
				}
				value.SeriesIndex = &number
			default:
				s.data.Libraries = previous
				return nil, fmt.Errorf("unsupported metadata override field %q", field)
			}
		}
		s.data.Libraries[libraryID][bookID] = value
	}
	if err := s.saveLocked(); err != nil {
		s.data.Libraries = previous
		return nil, err
	}
	s.generation++
	undo := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		current := s.data.Libraries
		s.data.Libraries = cloneOverrideLibraries(previous)
		if err := s.saveLocked(); err != nil {
			s.data.Libraries = current
			return err
		}
		s.generation++
		return nil
	}
	return undo, nil
}

// Reset forgets the named edits of one book (title, authors, series, series_index), so it reads from its files
// again. No fields means every edit of the book except its artwork. It returns an undo like ApplyWithUndo.
func (s *OverrideStore) Reset(libraryID, bookID string, fields ...string) (func() error, error) {
	for _, field := range fields {
		switch field {
		case "title", "authors", "series", "series_index", "tags", "publisher", "published", "language", "rating", "description", "identifiers", "title_sort", "author_sort":
		default:
			return nil, fmt.Errorf("unsupported metadata override field %q", field)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.data.Libraries[libraryID][bookID]
	if !ok {
		return func() error { return nil }, nil
	}
	previous := cloneOverrideLibraries(s.data.Libraries)
	all := len(fields) == 0
	has := func(name string) bool {
		for _, field := range fields {
			if field == name {
				return true
			}
		}
		return all
	}
	if has("title") {
		value.Title = ""
	}
	if has("authors") {
		value.Authors = nil
	}
	if has("series") {
		value.Series = ""
	}
	if has("series_index") {
		value.SeriesIndex = nil
	}
	if has("tags") {
		value.Tags = nil
	}
	if has("publisher") {
		value.Publisher = ""
	}
	if has("published") {
		value.Published = ""
	}
	if has("language") {
		value.Language = ""
	}
	if has("rating") {
		value.Rating = nil
	}
	if has("description") {
		value.Description = ""
	}
	if has("identifiers") {
		value.Identifiers = nil
	}
	if has("title_sort") {
		value.TitleSort = ""
	}
	if has("author_sort") {
		value.AuthorSort = ""
	}
	if value.Title == "" && len(value.Authors) == 0 && value.Series == "" && value.SeriesIndex == nil && value.ArtworkURL == "" && value.Provider == "" && value.ProviderID == "" &&
		len(value.Tags) == 0 && value.Publisher == "" && value.Published == "" && value.Language == "" && value.Rating == nil && value.Description == "" && len(value.Identifiers) == 0 && value.TitleSort == "" && value.AuthorSort == "" {
		delete(s.data.Libraries[libraryID], bookID)
	} else {
		s.data.Libraries[libraryID][bookID] = value
	}
	if err := s.saveLocked(); err != nil {
		s.data.Libraries = previous
		return nil, err
	}
	s.generation++
	return func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		current := s.data.Libraries
		s.data.Libraries = cloneOverrideLibraries(previous)
		if err := s.saveLocked(); err != nil {
			s.data.Libraries = current
			return err
		}
		s.generation++
		return nil
	}, nil
}

func splitOverrideList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// parseOverrideIdentifiers reads "isbn:978..., hardcover:dune" into a map of lowercase scheme to value.
func parseOverrideIdentifiers(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, part := range splitOverrideList(raw) {
		scheme, id, ok := strings.Cut(part, ":")
		scheme, id = strings.ToLower(strings.TrimSpace(scheme)), strings.TrimSpace(id)
		if !ok || scheme == "" || id == "" || strings.ContainsAny(scheme, " <>&\"'/") {
			return nil, fmt.Errorf("an identifier must look like scheme:value, not %q", part)
		}
		out[scheme] = id
	}
	if len(out) == 0 {
		return nil, errors.New("metadata override identifiers cannot be empty")
	}
	return out, nil
}

func splitOverrideAuthors(value string) []string {
	parts := strings.Split(value, " & ")
	authors := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			authors = append(authors, part)
		}
	}
	return authors
}

func (s *OverrideStore) apply(libraryID string, book Book) Book {
	s.mu.RLock()
	value, ok := s.data.Libraries[libraryID][book.ID]
	s.mu.RUnlock()
	if !ok {
		return book
	}
	if value.Title != "" {
		book.Title = value.Title
	}
	if len(value.Authors) != 0 {
		book.Authors = append([]string(nil), value.Authors...)
		book.AuthorSort = append([]string(nil), value.Authors...)
	}
	if value.Series != "" {
		book.Series = value.Series
	}
	if len(value.Tags) != 0 {
		book.Tags = append([]string(nil), value.Tags...)
	}
	if value.Publisher != "" {
		book.Publisher = value.Publisher
	}
	if value.Published != "" {
		book.Published = value.Published
	}
	if value.Language != "" {
		book.Language = value.Language
	}
	if value.Rating != nil {
		book.Rating = *value.Rating
	}
	if value.Description != "" {
		book.Description = value.Description
	}
	if len(value.Identifiers) != 0 {
		book.Identifiers = map[string]string{}
		for scheme, id := range value.Identifiers {
			book.Identifiers[scheme] = id
		}
	}
	if value.TitleSort != "" {
		book.TitleSort = value.TitleSort
	}
	if value.AuthorSort != "" {
		book.AuthorSort = splitOverrideAuthors(value.AuthorSort)
	}
	if value.SeriesIndex != nil {
		number := *value.SeriesIndex
		book.SeriesIndex = &number
	}
	return book
}

func (s *OverrideStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(s.path), ".metadata-overrides-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, s.path)
}

func cloneOverrideLibraries(source map[string]map[string]MetadataOverride) map[string]map[string]MetadataOverride {
	clone := make(map[string]map[string]MetadataOverride, len(source))
	for libraryID, books := range source {
		clone[libraryID] = make(map[string]MetadataOverride, len(books))
		for bookID, value := range books {
			value.Authors = append([]string(nil), value.Authors...)
			value.Tags = append([]string(nil), value.Tags...)
			if value.Rating != nil {
				rating := *value.Rating
				value.Rating = &rating
			}
			if value.Identifiers != nil {
				copied := make(map[string]string, len(value.Identifiers))
				for scheme, id := range value.Identifiers {
					copied[scheme] = id
				}
				value.Identifiers = copied
			}
			if value.SeriesIndex != nil {
				number := *value.SeriesIndex
				value.SeriesIndex = &number
			}
			clone[libraryID][bookID] = value
		}
	}
	return clone
}

type OverrideBackend struct {
	libraryID string
	backend   Backend
	overrides *OverrideStore
}

func (s *OverrideStore) Wrap(libraryID string, backend Backend) *OverrideBackend {
	return &OverrideBackend{libraryID: libraryID, backend: backend, overrides: s}
}

func (b *OverrideBackend) Underlying() Backend  { return b.backend }
func (b *OverrideBackend) Scan() (Stats, error) { return b.backend.Scan() }
func (b *OverrideBackend) Acquire(ctx context.Context, book Book) (Acquisition, error) {
	return b.backend.Acquire(ctx, book)
}
func (b *OverrideBackend) Books() []Book {
	books := b.backend.Books()
	for index := range books {
		books[index] = b.overrides.apply(b.libraryID, books[index])
	}
	return books
}
func (b *OverrideBackend) Book(id string) (Book, bool) {
	book, ok := b.backend.Book(id)
	if ok {
		book = b.overrides.apply(b.libraryID, book)
	}
	return book, ok
}
func (b *OverrideBackend) CatalogVersion() uint64 {
	var version uint64
	if backend, ok := b.backend.(VersionedBackend); ok {
		version = backend.CatalogVersion()
	}
	b.overrides.mu.RLock()
	generation := b.overrides.generation
	b.overrides.mu.RUnlock()
	return version + generation
}

func unwrapBackend(backend Backend) Backend {
	for {
		wrapper, ok := backend.(interface{ Underlying() Backend })
		if !ok {
			return backend
		}
		backend = wrapper.Underlying()
	}
}

func CoverCapability(backend Backend) (CoverBackend, bool) {
	provider, ok := unwrapBackend(backend).(CoverBackend)
	return provider, ok
}

func PageCapability(backend Backend) (PageBackend, bool) {
	provider, ok := unwrapBackend(backend).(PageBackend)
	return provider, ok
}

func MetadataHydrationCapability(backend Backend) (MetadataHydrationBackend, bool) {
	provider, ok := unwrapBackend(backend).(MetadataHydrationBackend)
	return provider, ok
}
