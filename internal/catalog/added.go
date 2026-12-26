package catalog

import "mochil/internal/added"

// SetAddedRecorder attaches the shared first-seen store to scans of this
// library. It is called before the first scan by the server configuration.
func (s *Store) SetAddedRecorder(libraryID string, recorder *added.Store) {
	s.added = recorder
	s.addedLibraryID = libraryID
}

func (s *Store) recordAdded(books []Book) error {
	if s.added == nil {
		return nil
	}
	observations := make([]added.Observation, 0, len(books))
	for _, book := range books {
		observations = append(observations, added.Observation{Path: book.Path, Size: book.Size, Modified: book.Modified})
	}
	return s.added.Observe(s.addedLibraryID, observations)
}
