package reading

func clonePosition(position Position) Position {
	position.KoSyncDocuments = append([]string(nil), position.KoSyncDocuments...)
	if position.WebAnchor != nil {
		anchor := *position.WebAnchor
		position.WebAnchor = &anchor
	}
	if position.Locators != nil {
		locators := make(map[string]string, len(position.Locators))
		for kind, locator := range position.Locators {
			locators[kind] = locator
		}
		position.Locators = locators
	}
	return position
}

func clonePositions(positions []Position) []Position {
	out := make([]Position, len(positions))
	for index := range positions {
		out[index] = clonePosition(positions[index])
	}
	return out
}

// ensureAccountLocked returns the account's position map, creating it if
// absent. The returned rollback (nil if nothing was created) removes exactly
// that fresh, still-empty map so a failed persist leaves the store exactly
// as it was -- without copying any other account's data.
func (s *Store) ensureAccountLocked(account string) (positions map[string]Position, rollback func()) {
	positions = s.data.Accounts[account]
	if positions != nil {
		return positions, nil
	}
	positions = map[string]Position{}
	s.data.Accounts[account] = positions
	return positions, func() { delete(s.data.Accounts, account) }
}

// capturePositionRollback records the prior value (if any) of positions[key]
// before it is overwritten, returning a closure that undoes exactly that one
// write. This replaces cloning the whole account/store for rollback: since a
// Position is never mutated through a reference after being stored (every
// update builds a fresh Position and its own Locators map/KoSyncDocuments
// slice), the single prior value is a sufficient, O(1) rollback.
func capturePositionRollback(positions map[string]Position, key string) func() {
	prior, had := positions[key]
	if had {
		return func() { positions[key] = prior }
	}
	return func() { delete(positions, key) }
}

// captureHistoryRollback is capturePositionRollback's equivalent for
// s.data.History[account][key]. Call it before any appendHistoryLocked call
// in the same operation so it captures the truly prior state.
func captureHistoryRollback(s *Store, account, key string) func() {
	entries := s.data.History[account]
	if entries == nil {
		return func() { delete(s.data.History, account) }
	}
	prior, had := entries[key]
	if had {
		return func() { s.data.History[account][key] = prior }
	}
	return func() { delete(s.data.History[account], key) }
}

func cloneStoreData(data storeData) storeData {
	clone := storeData{
		Version:  data.Version,
		Accounts: make(map[string]map[string]Position, len(data.Accounts)),
		History:  make(map[string]map[string][]Position, len(data.History)),
	}
	for account, positions := range data.Accounts {
		copyPositions := make(map[string]Position, len(positions))
		for key, position := range positions {
			copyPositions[key] = clonePosition(position)
		}
		clone.Accounts[account] = copyPositions
	}
	for account, histories := range data.History {
		copyHistories := make(map[string][]Position, len(histories))
		for key, history := range histories {
			copyHistory := make([]Position, len(history))
			for index, position := range history {
				copyHistory[index] = clonePosition(position)
			}
			copyHistories[key] = copyHistory
		}
		clone.History[account] = copyHistories
	}
	return clone
}
