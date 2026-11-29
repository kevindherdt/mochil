package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A rollback that cannot remove a file it already committed is not finished. Recording rolled_back made Recover treat it as
// terminal -- zero steps, no error -- so the leftover stayed in the library, was never looked at again, and Plan then refused
// that target forever. The transaction has to stay in rolling_back so the next recovery sees it.
func TestRollbackWithALeftoverStaysInRollingBack(t *testing.T) {
	executor, _, managed, journal := newTestExecutor(t, 1<<20)
	// The "committed" target is a non-empty directory, so removing it fails and the file cannot be verified either.
	target := filepath.Join(managed, "Author", "Book.epub")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "still-here"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	transaction := Transaction{
		ID:        "tx-manual",
		State:     TransactionCommitting,
		CreatedAt: 1,
		UpdatedAt: 1,
		Entries: []JournalEntry{{
			SourcePath:    "drop/Book.epub",
			TargetPath:    "Author/Book.epub",
			TemporaryPath: ".Author/Book.epub.part",
			Size:          4,
			SHA256:        "0000000000000000000000000000000000000000000000000000000000000000",
		}},
	}
	stored := Journal{Version: 1, Transactions: []Transaction{transaction}}
	if err := journal.Save(stored); err != nil {
		t.Fatal(err)
	}
	index := 0
	result, err := executor.failAndRollback(stored, index, transaction, 1, errors.New("verify failed"))
	if err == nil {
		t.Fatal("the failure must be reported")
	}
	if result.State != TransactionRollingBack {
		t.Fatalf("state = %q, want %q: a leftover recorded as rolled_back is never looked at again", result.State, TransactionRollingBack)
	}
	saved, loadErr := journal.Load()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if saved.Transactions[0].State != TransactionRollingBack {
		t.Fatalf("journal state = %q, want %q", saved.Transactions[0].State, TransactionRollingBack)
	}
	if _, statErr := os.Stat(filepath.Join(target, "still-here")); statErr != nil {
		t.Fatalf("the leftover disappeared: %v", statErr)
	}
}
