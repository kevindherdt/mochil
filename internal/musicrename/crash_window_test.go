package musicrename

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Apply renames the file and only then sets the move's Done flag, saving the ledger separately. A crash,
// or a failed save, in between leaves the file under its new name and the record saying it never moved —
// and revert used to skip exactly that case, so Undo reported success while the file kept the new name
// with no record of why.
func TestUndoRestoresAMoveTheLedgerNeverMarkedDone(t *testing.T) {
	engine := fixture(t, "dl/a.mp3")
	ledger, err := engine.Apply("music", []Move{{From: "dl/a.mp3", To: "dl/01 - A.mp3"}})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the crash window: the file is renamed, the record was never updated.
	ledger.Moves[0].Done = false
	if err := engine.save(ledger); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(engine.Root, "dl/01 - A.mp3")); err != nil {
		t.Fatalf("the fixture should have the file renamed: %v", err)
	}

	if _, err := engine.Undo(ledger.ID); err != nil {
		t.Fatalf("undo of an unmarked move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(engine.Root, "dl/a.mp3")); err != nil {
		t.Fatalf("the file was not put back: %v", err)
	}
	if _, err := os.Stat(filepath.Join(engine.Root, "dl/01 - A.mp3")); !os.IsNotExist(err) {
		t.Fatalf("the renamed file is still there: %v", err)
	}
}

// And undoing twice stops at the ledger's own guard rather than re-walking the files: "already undone" is
// the intended answer, and the point of this test is that it stays that way (the revert path below it is
// what used to miscount).
func TestUndoingTwiceStopsAtTheLedgerGuard(t *testing.T) {
	engine := fixture(t, "dl/a.mp3")
	ledger, err := engine.Apply("music", []Move{{From: "dl/a.mp3", To: "dl/01 - A.mp3"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Undo(ledger.ID); err != nil {
		t.Fatalf("first undo: %v", err)
	}
	if _, err := engine.Undo(ledger.ID); err == nil || !strings.Contains(err.Error(), "already undone") {
		t.Fatalf("second undo = %v, want the already-undone guard", err)
	}
}

// A file created at the target between plan/Apply's existence check and the rename must never be
// destroyed: the publish step has to fail without touching it.
func TestApplyDoesNotOverwriteATargetCreatedAfterTheCheck(t *testing.T) {
	engine := fixture(t, "dl/a.mp3")
	afterMissingCheck = func(to string) {
		afterMissingCheck = nil
		if err := os.WriteFile(to, []byte("new resident"), 0o600); err != nil {
			t.Errorf("create racing target: %v", err)
		}
	}
	defer func() { afterMissingCheck = nil }()
	ledger, err := engine.Apply("music", []Move{{From: "dl/a.mp3", To: "dl/01 - A.mp3"}})
	if err == nil {
		t.Fatalf("Apply overwrote the racing target: %+v", ledger)
	}
	body, readErr := os.ReadFile(filepath.Join(engine.Root, "dl/01 - A.mp3"))
	if readErr != nil || string(body) != "new resident" {
		t.Fatalf("racing target was overwritten = %q, %v", body, readErr)
	}
	if !exists(engine, "dl/a.mp3") {
		t.Fatal("failed Apply removed the source")
	}
}
