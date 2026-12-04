// Package filefacts keeps something learned by reading a book's file (an ISBN found in it, a match made for it) for as
// long as the file stays the same. If its size or date changes, what was kept is stale and is ignored.
package filefacts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mochil/internal/statefile"
)

// formatVersion 2 keeps more than one version of a fact per book. Two jobs can be reading the same
// book while its file is being replaced, and the older answer is still the truth about the older
// bytes, so dropping it loses work that is still valid.
const formatVersion = 2

// maxVersionsPerBook bounds the cache: the live version plus the one it replaced. Two concurrent jobs
// produce at most two snapshots; a third evicts whatever was written longest ago, so three snapshots in
// flight can evict a live entry. Recomputing it is the accepted cost -- serving one version's facts for
// another version's bytes is not, which is why every read is still version-exact.
const maxVersionsPerBook = 2

type entry[T any] struct {
	Value    T         `json:"value"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type fileData[T any] struct {
	Version int `json:"version"`
	// library -> book -> what was learned about each version of that file, oldest write first.
	Books map[string]map[string][]entry[T] `json:"books"`
}

type Store[T any] struct {
	mu   sync.Mutex
	path string
	data fileData[T]
}

// Open reads the kept facts; an empty path keeps them in memory only. A file written before facts were
// version-keyed still loads: each single fact becomes the one-element set it always meant.
func Open[T any](path string) (*Store[T], error) {
	store := &Store[T]{path: path, data: fileData[T]{Version: formatVersion, Books: map[string]map[string][]entry[T]{}}}
	if path == "" {
		return store, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Version int             `json:"version"`
		Books   json.RawMessage `json:"books"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || (envelope.Version != 1 && envelope.Version != formatVersion) {
		return nil, errors.New("the stored facts in " + filepath.Base(path) + " are unreadable")
	}
	if len(envelope.Books) > 0 {
		switch envelope.Version {
		case 1:
			var flat map[string]map[string]entry[T]
			if err := json.Unmarshal(envelope.Books, &flat); err != nil {
				return nil, errors.New("the stored facts in " + filepath.Base(path) + " are unreadable")
			}
			for library, books := range flat {
				for book, single := range books {
					if store.data.Books[library] == nil {
						store.data.Books[library] = map[string][]entry[T]{}
					}
					store.data.Books[library][book] = []entry[T]{single}
				}
			}
		case formatVersion:
			if err := json.Unmarshal(envelope.Books, &store.data.Books); err != nil {
				return nil, errors.New("the stored facts in " + filepath.Base(path) + " are unreadable")
			}
		}
	}
	if store.data.Books == nil {
		store.data.Books = map[string]map[string][]entry[T]{}
	}
	return store, nil
}

// Get returns what was learned about this exact version of a book's file. A fact filed for another
// version is never returned, so a changed file can never be served the old answer.
func (s *Store[T]) Get(library, book string, size int64, modified time.Time) (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, stored := range s.data.Books[library][book] {
		if stored.Size == size && stored.Modified.Equal(modified) {
			return stored.Value, true
		}
	}
	var zero T
	return zero, false
}

// Update files a fact for this exact version of a book's file. merge sees what is already filed under
// the same version -- haveStored is false when that version is not cached -- so the caller's policy
// (never downgrade a settled answer to an unresolved one) runs inside the lock, against the value the
// next writer would actually have overwritten. Time is never consulted: only the (size, date) pair
// decides which facts belong together.
func (s *Store[T]) Update(library, book string, size int64, modified time.Time, merge func(stored T, haveStored bool) T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Books[library] == nil {
		s.data.Books[library] = map[string][]entry[T]{}
	}
	var zero T
	filed := false
	written := make([]entry[T], 0, len(s.data.Books[library][book])+1)
	for _, stored := range s.data.Books[library][book] {
		if stored.Size == size && stored.Modified.Equal(modified) {
			stored.Value = merge(stored.Value, true)
			filed = true
		}
		written = append(written, stored)
	}
	if !filed {
		written = append(written, entry[T]{Value: merge(zero, false), Size: size, Modified: modified})
	} else {
		// The version just written becomes the most recently used one.
		for i := range written {
			if written[i].Size == size && written[i].Modified.Equal(modified) {
				touched := written[i]
				written = append(append(written[:i:i], written[i+1:]...), touched)
				break
			}
		}
	}
	s.data.Books[library][book] = capped(written)
}

// Put files a fact for this exact version without consulting what is already there. Use Update when a
// concurrent writer's answer must be preserved; Put is for a value that is complete on its own.
func (s *Store[T]) Put(library, book string, size int64, modified time.Time, value T) {
	s.Update(library, book, size, modified, func(T, bool) T { return value })
}

// Rekey moves what is filed about one version of a book's file onto another version, for a rewrite that
// changes the bytes without changing the fact -- embedding metadata into the file. combine decides the
// outcome when the new version is already filed: an answer another job settled there is never
// displaced. The old version is always dropped, because it describes bytes that no longer exist.
func (s *Store[T]) Rekey(library, book string, oldSize int64, oldModified time.Time, newSize int64, newModified time.Time,
	combine func(moved, existing T, haveExisting bool) T,
) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	versions := s.data.Books[library][book]
	movedAt := -1
	for i, stored := range versions {
		if stored.Size == oldSize && stored.Modified.Equal(oldModified) {
			movedAt = i
			break
		}
	}
	if movedAt < 0 {
		return false
	}
	moved := versions[movedAt].Value
	rest := make([]entry[T], 0, len(versions))
	rest = append(rest, versions[:movedAt]...)
	rest = append(rest, versions[movedAt+1:]...)
	var zero T
	written := make([]entry[T], 0, len(rest)+1)
	landed := false
	for _, stored := range rest {
		if stored.Size == newSize && stored.Modified.Equal(newModified) {
			stored.Value = combine(moved, stored.Value, true)
			landed = true
		}
		written = append(written, stored)
	}
	if !landed {
		written = append(written, entry[T]{Value: combine(moved, zero, false), Size: newSize, Modified: newModified})
	} else {
		for i := range written {
			if written[i].Size == newSize && written[i].Modified.Equal(newModified) {
				touched := written[i]
				written = append(append(written[:i:i], written[i+1:]...), touched)
				break
			}
		}
	}
	s.data.Books[library][book] = capped(written)
	return true
}

// Remove forgets what was learned about one book, so the next lookup redoes it.
// The rest of the cache is untouched.
func (s *Store[T]) Remove(library, book string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	books, ok := s.data.Books[library]
	if !ok {
		return false
	}
	if _, ok := books[book]; !ok {
		return false
	}
	delete(books, book)
	return true
}

// capped drops the versions written longest ago so a book never holds more than maxVersionsPerBook.
func capped[T any](versions []entry[T]) []entry[T] {
	if len(versions) <= maxVersionsPerBook {
		return versions
	}
	kept := make([]entry[T], maxVersionsPerBook)
	copy(kept, versions[len(versions)-maxVersionsPerBook:])
	return kept
}

// saveTestHook lets tests observe Save() while it still holds the lock, mid-write -- nil and free in
// production. It exists to prove the lock covers the entire write, not just the marshal.
var saveTestHook func()

func (s *Store[T]) Save() error {
	if s.path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if saveTestHook != nil {
		saveTestHook()
	}
	s.data.Version = formatVersion
	return statefile.WriteJSON(s.path, s.data, statefile.WriteOptions{Prefix: ".facts-*"})
}
