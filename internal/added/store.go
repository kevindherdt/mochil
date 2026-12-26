// Package added remembers when each catalogue item was first seen by the
// server, independently from the item's own file modification date. The state
// is one small JSON file shared by every library kind so rebuilding a
// catalogue cache or restarting the process does not invent new arrival dates.
package added

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"mochil/internal/statefile"
)

const (
	stateVersion      = 1
	maximumStateBytes = 64 << 20
	maximumEntries    = 1_000_000
	ForgetAfter       = 90 * 24 * time.Hour
)

// Observation is one item found by a library scan. Path is the item's identity
// inside the library; Size and Modified let a rename or move with the same file
// facts keep its first-seen date. NoMoveMatch disables that pairing for items
// such as podcast episodes where equal empty sizes/dates are not evidence of a
// rename.
type Observation struct {
	Path        string
	Size        int64
	Modified    time.Time
	NoMoveMatch bool
}

type entry struct {
	Path         string `json:"path"`
	Size         int64  `json:"size"`
	Modified     int64  `json:"modified"` // UnixNano; exact file date for rename matching
	AddedAt      int64  `json:"added_at"` // UnixMilli
	MissingSince int64  `json:"missing_since,omitempty"`
}

type libraryState struct {
	Items []entry `json:"items"`
}

type stateFile struct {
	Version   int                     `json:"version"`
	Libraries map[string]libraryState `json:"libraries"`
}

type Store struct {
	path string
	mu   sync.RWMutex
	now  func() time.Time
	data stateFile
}

func Open(path string) (*Store, error) {
	store := &Store{
		path: path,
		now:  time.Now,
		data: stateFile{Version: stateVersion, Libraries: map[string]libraryState{}},
	}
	if path == "" {
		return store, nil
	}
	var decoded stateFile
	err := statefile.DecodeJSON(path, maximumStateBytes, &decoded)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("decode added state: %w", err)
	}
	if decoded.Version != stateVersion {
		return nil, fmt.Errorf("unsupported added state version %d", decoded.Version)
	}
	if decoded.Libraries == nil {
		decoded.Libraries = map[string]libraryState{}
	}
	total := 0
	for _, library := range decoded.Libraries {
		total += len(library.Items)
		if total > maximumEntries {
			return nil, errors.New("added state exceeds its entry limit")
		}
	}
	store.data = decoded
	return store, nil
}

// SetClock replaces the time source used for found/missing timestamps. It is
// meant for deterministic tests; production leaves the default time.Now.
func (s *Store) SetClock(now func() time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if now == nil {
		s.now = time.Now
		return
	}
	s.now = now
}

func (s *Store) Now() time.Time {
	if s == nil {
		return time.Now().UTC()
	}
	s.mu.RLock()
	now := s.now
	s.mu.RUnlock()
	return now().UTC()
}

func (s *Store) Known(libraryID string) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.data.Libraries[libraryID]
	return ok
}

func (s *Store) Observe(libraryID string, observations []Observation) error {
	if s == nil {
		return nil
	}
	now := s.Now()
	items := normalizeObservations(observations)
	s.mu.Lock()
	defer s.mu.Unlock()
	library, exists := s.data.Libraries[libraryID]
	if !exists {
		entries := make([]entry, 0, len(items))
		for _, item := range items {
			entries = append(entries, newEntry(item, itemModifiedOrNow(item, now), now))
		}
		sortEntries(entries)
		s.data.Libraries[libraryID] = libraryState{Items: entries}
		if len(entries) == 0 {
			// The library is known in memory so its first real item is a new
			// arrival, but an empty scan must not create or rewrite state.
			return nil
		}
		return s.saveLocked()
	}

	dirty := false
	byPath := make(map[string]int, len(library.Items))
	for index, existing := range library.Items {
		byPath[existing.Path] = index
	}
	matched := make([]bool, len(library.Items))
	next := make([]entry, 0, len(items)+len(library.Items))
	pending := make([]Observation, 0, len(items))
	for _, item := range items {
		index, exact := byPath[item.Path]
		if !exact {
			pending = append(pending, item)
			continue
		}
		existing := library.Items[index]
		matched[index] = true
		if existing.MissingSince != 0 {
			existing.MissingSince = 0
			dirty = true
		}
		modified := item.Modified.UnixNano()
		if existing.Size != item.Size || existing.Modified != modified {
			existing.Size, existing.Modified = item.Size, modified
			dirty = true
		}
		next = append(next, existing)
	}

	orphans := make(map[fileSignature][]int)
	for index, existing := range library.Items {
		if matched[index] {
			continue
		}
		key := fileSignature{size: existing.Size, modified: existing.Modified}
		orphans[key] = append(orphans[key], index)
	}
	for key := range orphans {
		indexes := orphans[key]
		sort.SliceStable(indexes, func(i, j int) bool {
			left, right := library.Items[indexes[i]], library.Items[indexes[j]]
			if left.AddedAt != right.AddedAt {
				return left.AddedAt < right.AddedAt
			}
			return left.Path < right.Path
		})
		orphans[key] = indexes
	}

	for _, item := range pending {
		if !item.NoMoveMatch {
			key := fileSignature{size: item.Size, modified: item.Modified.UnixNano()}
			if indexes := orphans[key]; len(indexes) > 0 {
				index := indexes[0]
				orphans[key] = indexes[1:]
				existing := library.Items[index]
				matched[index] = true
				existing.Path = item.Path
				existing.Size = item.Size
				existing.Modified = item.Modified.UnixNano()
				existing.MissingSince = 0
				next = append(next, existing)
				dirty = true
				continue
			}
		}
		next = append(next, newEntry(item, now, now))
		dirty = true
	}

	for index, existing := range library.Items {
		if matched[index] {
			continue
		}
		if existing.MissingSince == 0 {
			existing.MissingSince = now.UnixMilli()
			dirty = true
			next = append(next, existing)
			continue
		}
		if now.Sub(time.UnixMilli(existing.MissingSince)) > ForgetAfter {
			dirty = true
			continue
		}
		next = append(next, existing)
	}
	if !dirty {
		return nil
	}
	if len(next) > maximumEntries {
		return errors.New("added state exceeds its entry limit")
	}
	sortEntries(next)
	library.Items = next
	s.data.Libraries[libraryID] = library
	return s.saveLocked()
}

type fileSignature struct {
	size     int64
	modified int64
}

func normalizeObservations(observations []Observation) []Observation {
	seen := make(map[string]bool, len(observations))
	out := make([]Observation, 0, len(observations))
	for _, item := range observations {
		if item.Path == "" || seen[item.Path] {
			continue
		}
		seen[item.Path] = true
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func itemModifiedOrNow(item Observation, now time.Time) time.Time {
	if item.Modified.IsZero() {
		return now
	}
	return item.Modified
}

func newEntry(item Observation, addedAt time.Time, now time.Time) entry {
	if addedAt.IsZero() {
		addedAt = now
	}
	return entry{
		Path:     item.Path,
		Size:     item.Size,
		Modified: item.Modified.UnixNano(),
		AddedAt:  addedAt.UTC().UnixMilli(),
	}
}

func sortEntries(entries []entry) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
}

func (s *Store) saveLocked() error {
	return statefile.WriteJSONBounded(s.path, s.data, maximumStateBytes, statefile.WriteOptions{
		Prefix:  ".mochil-added-*",
		DirPerm: 0o750,
		Indent:  "  ",
	})
}

func (s *Store) AddedAt(libraryID, path string) (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	library, ok := s.data.Libraries[libraryID]
	if !ok {
		return time.Time{}, false
	}
	for _, existing := range library.Items {
		if existing.Path == path {
			return time.UnixMilli(existing.AddedAt).UTC(), true
		}
	}
	return time.Time{}, false
}

func (s *Store) Times(libraryID string) map[string]time.Time {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	library, ok := s.data.Libraries[libraryID]
	if !ok || len(library.Items) == 0 {
		return nil
	}
	out := make(map[string]time.Time, len(library.Items))
	for _, existing := range library.Items {
		out[existing.Path] = time.UnixMilli(existing.AddedAt).UTC()
	}
	return out
}
