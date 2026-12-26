package jellyfinsource

// HasConnections reports whether any account has at least one stored
// connection. It is process-wide because optional modules run for the server,
// not for a single account.
func (s *Store) HasConnections() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, connections := range s.data.Accounts {
		if len(connections) > 0 {
			return true
		}
	}
	return false
}
