package catalog

import (
	"errors"
	"strings"
)

// BookID is the identity a publication gets from its path relative to its library folder; a book moved to the same
// relative path in another library keeps it.
func BookID(relativePath string) string { return bookID(relativePath) }

// Transfer carries the corrections made to books in one library over to the same books in another (ids maps the old
// book ID to the new one). With move the corrections leave the source library; without, they are copied. The returned
// action puts both libraries back as they were.
func (s *OverrideStore) Transfer(from, to string, ids map[string]string, move bool) (func() error, error) {
	if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" || from == to {
		return nil, errors.New("a transfer needs two different libraries")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := cloneOverrideLibraries(s.data.Libraries)
	moved := 0
	for oldID, newID := range ids {
		value, ok := s.data.Libraries[from][oldID]
		if !ok {
			continue
		}
		if s.data.Libraries[to] == nil {
			s.data.Libraries[to] = map[string]MetadataOverride{}
		}
		s.data.Libraries[to][newID] = value
		if move {
			delete(s.data.Libraries[from], oldID)
		}
		moved++
	}
	if moved == 0 {
		return func() error { return nil }, nil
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
		s.data.Libraries = previous
		if err := s.saveLocked(); err != nil {
			s.data.Libraries = current
			return err
		}
		s.generation++
		return nil
	}, nil
}
