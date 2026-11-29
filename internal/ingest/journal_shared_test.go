package ingest

import (
	"path/filepath"
	"testing"
)

// Two executors over one journal path must share one store, and therefore one mutex. A live reload builds a new executor over
// the same file, and separate mutexes let both read, change and write it back, losing acknowledged transactions.
func TestJournalStoreIsSharedPerPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "managed-ingest.json")
	first := NewJournalStore(path)
	second := NewJournalStore(path)
	if first != second {
		t.Fatal("two journal stores for one path; their mutexes cannot serialise each other")
	}
	if other := NewJournalStore(path + ".other"); other == first {
		t.Fatal("different paths shared one store")
	}
}
