package audio

import "mochil/internal/added"

// SetAddedRecorder attaches the shared first-seen store to scans of this
// library. The store already knows its own library ID.
func (s *Store) SetAddedRecorder(_ string, recorder *added.Store) {
	s.added = recorder
}

func (s *Store) recordAdded(items []Item) error {
	if s.added == nil {
		return nil
	}
	observations := make([]added.Observation, 0, len(items))
	for _, item := range items {
		observations = append(observations, added.Observation{Path: item.Path, Size: item.Size, Modified: item.Modified})
	}
	return s.added.Observe(s.libraryID, observations)
}
