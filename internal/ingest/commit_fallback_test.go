package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The copy fallback exists for filesystems without hard links; it must not soften the link's promise, which is that
// a target that already exists is never overwritten.
func TestCopyExclusiveKeepsTheNoClobberGuarantee(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "temporary")
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(source, []byte("book"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := copyExclusive(source, target); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "book" {
		t.Fatalf("target after commit: %q %v", got, err)
	}

	if err := os.WriteFile(target, []byte("someone else"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyExclusive(source, target); !errors.Is(err, os.ErrExist) {
		t.Fatalf("a second commit was not refused: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "someone else" {
		t.Fatalf("the existing target was overwritten: %q %v", got, err)
	}
}
