package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The publish step exists for filesystems without hard links; it must not soften the link's promise, which is that a
// target already there is never overwritten, and it must not put a partial file at the final path either.
func TestPublishByRenameKeepsTheNoClobberGuarantee(t *testing.T) {
	dir := t.TempDir()
	temporary := filepath.Join(dir, "temporary")
	target := filepath.Join(dir, "target")
	book := strings.Repeat("page", 4096)
	if err := os.WriteFile(temporary, []byte(book), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := publishByRename(temporary, target); err != nil {
		t.Fatalf("first publish: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != book {
		t.Fatalf("target after publish: %d bytes, %v", len(got), err)
	}
	if _, err := os.Lstat(temporary); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temporary outlived the publish: %v", err)
	}

	if err := os.WriteFile(temporary, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := publishByRename(temporary, target); !errors.Is(err, errTargetExists) {
		t.Fatalf("a second publish was not refused: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != book {
		t.Fatalf("the existing target was touched: %d bytes, %v", len(got), err)
	}
}
