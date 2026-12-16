package ingest

import (
	"os"
	"path/filepath"
	"sync"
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

// A live reload builds a second executor over the same journal path while the old one may still be planning.
// Both Plans used to Load the same journal, append independently and Save, so whichever saved second erased the
// first transaction even though the first caller was told 201 Created.
func TestTwoExecutorsPlanningConcurrentlyKeepBothTransactions(t *testing.T) {
	root := t.TempDir()
	incoming := filepath.Join(root, "incoming")
	managed := filepath.Join(root, "managed")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	journal := NewJournalStore(filepath.Join(root, "state", "ingest.json"))
	first, err := NewExecutor(incoming, managed, journal, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewExecutor(incoming, managed, journal, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.epub", "two.epub"} {
		if err := os.WriteFile(filepath.Join(incoming, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	barrier := sync.WaitGroup{}
	barrier.Add(2)
	planJournalHook = func() {
		barrier.Done()
		barrier.Wait()
	}
	defer func() { planJournalHook = nil }()

	type outcome struct {
		transaction Transaction
		err         error
	}
	results := make(chan outcome, 2)
	go func() {
		transaction, planErr := first.Plan([]PlanEntry{{SourcePath: "one.epub", TargetPath: "Library/one.epub"}})
		results <- outcome{transaction, planErr}
	}()
	go func() {
		transaction, planErr := second.Plan([]PlanEntry{{SourcePath: "two.epub", TargetPath: "Library/two.epub"}})
		results <- outcome{transaction, planErr}
	}()
	ids := make(map[string]bool, 2)
	for i := 0; i < 2; i++ {
		result := <-results
		if result.err != nil {
			t.Fatalf("concurrent plan: %v", result.err)
		}
		ids[result.transaction.ID] = true
	}
	stored, err := journal.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Transactions) != 2 || len(ids) != 2 {
		t.Fatalf("stored transactions = %d, planned = %d: %#v", len(stored.Transactions), len(ids), stored.Transactions)
	}
	for _, transaction := range stored.Transactions {
		if !ids[transaction.ID] {
			t.Fatalf("unexpected transaction %q in journal", transaction.ID)
		}
	}
}
