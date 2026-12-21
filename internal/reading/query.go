package reading

import "sort"

type ExportEntry struct {
	Position Position   `json:"position"`
	History  []Position `json:"history,omitempty"`
}

type AccountExport struct {
	Version int           `json:"version"`
	Items   []ExportEntry `json:"items"`
}

// ExportAccount returns all current and recent reading positions for one
// account, including dismissed items that ordinary Continue views omit.
func (s *Store) ExportAccount(account string) AccountExport {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := AccountExport{Version: 1, Items: make([]ExportEntry, 0, len(s.data.Accounts[account]))}
	for key, position := range s.data.Accounts[account] {
		result.Items = append(result.Items, ExportEntry{Position: clonePosition(position), History: clonePositions(s.data.History[account][key])})
	}
	sort.Slice(result.Items, func(i, j int) bool {
		left, right := result.Items[i].Position, result.Items[j].Position
		if left.LibraryID == right.LibraryID {
			return left.BookID < right.BookID
		}
		return left.LibraryID < right.LibraryID
	})
	return result
}

func (s *Store) History(account, libraryID, bookID string) []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clonePositions(s.data.History[account][readingKey(libraryID, bookID)])
}

func (s *Store) Get(account, libraryID, bookID string) (Position, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	position, ok := s.data.Accounts[account][readingKey(libraryID, bookID)]
	return clonePosition(position), ok
}

// Snapshot returns one account's whole position map, cloned under a single read lock. It exists for callers that
// need to ask about many books at once — the library's reading-status filter runs over thousands of books in one
// shelf scan, and calling Get per book would take the lock thousands of times while the query holds its own scan.
// SnapshotStatus is Snapshot without the per-position locators, anchors and KoSync document lists -- the fields a
// "which shelf is this book on?" question never reads. The deep clone cost 22 ms and 14 MB for 20,000 positions (80,066
// allocations) on every status-filtered page; this is one map of small structs. Treat the result as read-only: the
// pointer fields are shared with the store.
func (s *Store) SnapshotStatus(account string) map[string]Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	source := s.data.Accounts[account]
	out := make(map[string]Position, len(source))
	for key, position := range source {
		position.KoSyncDocuments = nil
		position.WebAnchor = nil
		position.Locators = nil
		out[key] = position
	}
	return out
}

func (s *Store) Snapshot(account string) map[string]Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	source := s.data.Accounts[account]
	out := make(map[string]Position, len(source))
	for key, position := range source {
		out[key] = clonePosition(position)
	}
	return out
}

// FindKoSyncDocument answers which book a KoSync document hash refers to. The same file can sit in
// more than one library and be linked from each, so the answer cannot be whichever copy the account
// map yields first: a push carries only the hash, and alternated between the copies, dropping the
// reading position, highlights and notes of one of them. The copy read most recently wins, with the
// key as a stable tie-break, so the same document always resolves to the same book.
func (s *Store) FindKoSyncDocument(account, document string) (Position, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var newest Position
	found := false
	for _, position := range s.data.Accounts[account] {
		if position.KoSyncDocument != document && !containsString(position.KoSyncDocuments, document) {
			continue
		}
		if !found || position.UpdatedAt > newest.UpdatedAt ||
			position.UpdatedAt == newest.UpdatedAt && (position.LibraryID < newest.LibraryID ||
				position.LibraryID == newest.LibraryID && position.BookID < newest.BookID) {
			newest, found = position, true
		}
	}
	if !found {
		return Position{}, false
	}
	return clonePosition(newest), true
}

func (s *Store) List(account string, finished bool) []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listPositions(s.data.Accounts[account], finished, 0, "")
}

// ListLimit returns only the newest matching positions. The working set stays
// bounded by limit, so small navigation surfaces do not clone an entire large
// account history merely to show its first rows. A non-positive limit means
// unbounded and retains List's export-oriented behavior.
func (s *Store) ListLimit(account string, finished bool, limit int) []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listPositions(s.data.Accounts[account], finished, limit, "")
}

// ListLibraryLimit returns newest positions for one shelf without cloning or
// sorting unrelated account history.
// Started reports whether the reader got somewhere. Opening a book on page one to look at it
// is not reading, and the continue shelf is only for books actually in progress.
func (p Position) Started() bool { return p.Fraction > 0 }

// Parked reports whether the reader explicitly put the book aside: on hold, or dropped.
func (p Position) Parked() bool { return p.Status == StatusOnHold || p.Status == StatusDropped }

// ListContinue returns what the reader is in the middle of: unfinished, not dismissed, not
// deliberately parked, and actually started — newest reading position first, so the shelf
// reads as "most recently read".
func (s *Store) ListContinue(account string, libraryID string, limit int) []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	source := s.data.Accounts[account]
	filter := positionFilter{libraryID: libraryID, continueOnly: true}
	if limit > 0 {
		return listTopK(source, limit, filter)
	}
	candidates := make([]Position, 0, len(source))
	for _, position := range source {
		if filter.matches(&position) {
			candidates = append(candidates, position)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return positionBefore(candidates[i], candidates[j]) })
	for index := range candidates {
		candidates[index] = clonePosition(candidates[index])
	}
	return candidates
}

func (s *Store) ListLibraryLimit(account string, finished bool, libraryID string, limit int) []Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listPositions(s.data.Accounts[account], finished, limit, libraryID)
}

func (s *Store) Has(account string, finished bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, position := range s.data.Accounts[account] {
		if position.Finished == finished && !position.Dismissed {
			return true
		}
	}
	return false
}

func listPositions(source map[string]Position, finished bool, limit int, libraryID string) []Position {
	filter := positionFilter{finished: finished, libraryID: libraryID}
	if limit > 0 {
		return listTopK(source, limit, filter)
	}
	// Collect first, then sort once. The old insert-in-place loop copied the
	// matched slice per match, so an unbounded list (limit 0, which the KOReader
	// statistics and matching paths ask for) was quadratic in a large history
	// while holding the store's read lock.
	positions := make([]Position, 0, len(source))
	for _, position := range source {
		if !filter.matches(&position) {
			continue
		}
		positions = append(positions, position)
	}
	sort.Slice(positions, func(left, right int) bool { return positionBefore(positions[left], positions[right]) })
	for index := range positions {
		positions[index] = clonePosition(positions[index])
	}
	return positions
}

// positionFilter describes the rows a list query keeps while scanning.
type positionFilter struct {
	finished     bool
	libraryID    string
	continueOnly bool
}

func (f positionFilter) matches(position *Position) bool {
	if f.continueOnly {
		if position.Finished || position.Dismissed || position.Parked() || !position.Started() {
			return false
		}
	} else if position.Finished != f.finished || position.Dismissed {
		return false
	}
	return f.libraryID == "" || position.LibraryID == f.libraryID
}

// listTopK scans source once and keeps only the best limit matches in a
// bounded max-heap whose root is the worst retained position. Full histories
// no longer allocate and sort a clone-sized slice just to return a handful of
// newest rows; only the final limit positions are cloned.
func listTopK(source map[string]Position, limit int, filter positionFilter) []Position {
	capacity := limit
	if capacity > len(source) {
		capacity = len(source)
	}
	positions := make([]Position, 0, capacity)
	for _, position := range source {
		if !filter.matches(&position) {
			continue
		}
		if len(positions) < limit {
			positions = append(positions, position)
			siftUpWorst(positions, len(positions)-1)
			continue
		}
		worst := &positions[0]
		if position.UpdatedAt > worst.UpdatedAt ||
			position.UpdatedAt == worst.UpdatedAt && (position.LibraryID < worst.LibraryID ||
				position.LibraryID == worst.LibraryID && position.BookID < worst.BookID) {
			*worst = position
			siftDownWorst(positions, 0)
		}
	}
	sort.Slice(positions, func(i, j int) bool { return positionBefore(positions[i], positions[j]) })
	for index := range positions {
		positions[index] = clonePosition(positions[index])
	}
	return positions
}

// siftUpWorst restores the heap where every parent is no better than its
// children, so positions[0] is the worst retained match.
func siftUpWorst(heap []Position, index int) {
	for index > 0 {
		parent := (index - 1) / 2
		if !positionBefore(heap[parent], heap[index]) {
			break
		}
		heap[parent], heap[index] = heap[index], heap[parent]
		index = parent
	}
}

func siftDownWorst(heap []Position, index int) {
	for {
		left := 2*index + 1
		if left >= len(heap) {
			return
		}
		worst := left
		if right := left + 1; right < len(heap) && positionBefore(heap[left], heap[right]) {
			worst = right
		}
		if !positionBefore(heap[index], heap[worst]) {
			return
		}
		heap[index], heap[worst] = heap[worst], heap[index]
		index = worst
	}
}

func positionBefore(left, right Position) bool {
	if left.UpdatedAt != right.UpdatedAt {
		return left.UpdatedAt > right.UpdatedAt
	}
	if left.LibraryID != right.LibraryID {
		return left.LibraryID < right.LibraryID
	}
	return left.BookID < right.BookID
}
