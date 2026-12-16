package reading

import "fmt"

// Transfer moves everyone's place in books from one library to the same books in another (ids maps old book ID to
// new), so a book moved between libraries is still where each reader left it. The returned action restores the
// previous state.
func (s *Store) Transfer(fromLibrary, toLibrary string, ids map[string]string) (func() error, error) {
	if fromLibrary == "" || toLibrary == "" || fromLibrary == toLibrary {
		return nil, fmt.Errorf("a transfer needs two different libraries")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.snapshotLocked()
	changed := false
	// What the move overwrites at the destination. Without this the undo is only the inverse move, so a
	// reader who already had a place in the target book comes back to nothing at all — the displaced
	// position and its history are simply gone (annotations.Transfer keeps the same list for this reason).
	type displacedPlace struct {
		account    string
		key        string
		position   Position
		history    []Position
		hasHistory bool
	}
	var displaced []displacedPlace
	type movedPosition struct {
		account string
		oldID   string
		oldKey  string
		newKey  string
	}
	var movedPositions []movedPosition
	for account := range previous.Accounts {
		places := s.data.Accounts[account]
		for oldID, newID := range ids {
			oldKey := readingKey(fromLibrary, oldID)
			// The source is read from the snapshot, not from the map being mutated: with chained ids
			// (a→b, b→c) or a swap, reading what a previous iteration already wrote makes the result
			// depend on map iteration order.
			position, ok := previous.Accounts[account][oldKey]
			if !ok {
				continue
			}
			newKey := readingKey(toLibrary, newID)
			if newKey != oldKey {
				if existing, taken := places[newKey]; taken {
					entry := displacedPlace{account: account, key: newKey, position: existing}
					if entries, ok := previous.History[account][newKey]; ok {
						entry.history = append([]Position(nil), entries...)
						entry.hasHistory = true
					}
					displaced = append(displaced, entry)
				}
			}
			position.LibraryID, position.BookID = toLibrary, newID
			places[newKey] = position
			delete(places, oldKey)
			movedPositions = append(movedPositions, movedPosition{account: account, oldID: oldID, oldKey: oldKey, newKey: newKey})
			changed = true
			if entries, ok := previous.History[account][oldKey]; ok {
				moved := append([]Position(nil), entries...)
				for i := range moved {
					moved[i].LibraryID, moved[i].BookID = toLibrary, newID
				}
				if s.data.History[account] == nil {
					s.data.History[account] = map[string][]Position{}
				}
				s.data.History[account][newKey] = moved
				delete(s.data.History[account], oldKey)
			}
		}
	}
	if !changed {
		return func() error { return nil }, nil
	}
	s.markDirtyLocked()
	if err := s.saveLocked(); err != nil {
		s.data = previous
		s.markDirtyLocked()
		return nil, err
	}
	// Undoing moves only the positions this transfer carried back rather than restoring a snapshot, so
	// progress saved since is kept and a resident position at a target key that was never carried stays
	// where it belongs. It also puts back anything the transfer displaced.
	return func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		before := s.snapshotLocked()
		restored := false
		for _, move := range movedPositions {
			places := s.data.Accounts[move.account]
			if places == nil {
				continue
			}
			position, ok := places[move.newKey]
			if !ok {
				continue
			}
			delete(places, move.newKey)
			position.LibraryID, position.BookID = fromLibrary, move.oldID
			places[move.oldKey] = position
			if entries, ok := s.data.History[move.account][move.newKey]; ok {
				history := append([]Position(nil), entries...)
				for i := range history {
					history[i].LibraryID, history[i].BookID = fromLibrary, move.oldID
				}
				if s.data.History[move.account] == nil {
					s.data.History[move.account] = map[string][]Position{}
				}
				s.data.History[move.account][move.oldKey] = history
				delete(s.data.History[move.account], move.newKey)
			}
			restored = true
		}
		for _, entry := range displaced {
			places := s.data.Accounts[entry.account]
			if places == nil {
				places = map[string]Position{}
				s.data.Accounts[entry.account] = places
			}
			// A key someone has written to since the transfer belongs to them, not to the undo.
			if _, taken := places[entry.key]; taken {
				continue
			}
			places[entry.key] = entry.position
			if entry.hasHistory && len(s.data.History[entry.account][entry.key]) == 0 {
				// The account may have been purged between the move and the undo, which deletes its
				// History map along with everything else; recreating it here is what keeps the write
				// below from panicking on a nil map.
				if s.data.History[entry.account] == nil {
					s.data.History[entry.account] = map[string][]Position{}
				}
				s.data.History[entry.account][entry.key] = entry.history
			}
			restored = true
		}
		if !restored {
			return nil
		}
		s.markDirtyLocked()
		if err := s.saveLocked(); err != nil {
			s.data = before
			s.markDirtyLocked()
			return err
		}
		return nil
	}, nil
}
