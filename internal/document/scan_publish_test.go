package document

import (
	"os"
	"path/filepath"
	"testing"
)

// Scan used to return before publishing when the cache file could not be written, so a full disk (or a
// read-only cache directory) turned a successful walk into an empty library — every scan, forever, until
// the disk was fixed. The video and audio scans already publish first for exactly this reason.
func TestScanPublishesWhatItFoundEvenWhenTheCacheCannotBeWritten(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# A note\n\nSome text."), 0o600); err != nil {
		t.Fatal(err)
	}
	// A cache path whose parent is a regular file: every write fails, deterministically and without
	// needing a full disk.
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore("notes", root, filepath.Join(blocker, "documents.json"))

	stats, err := store.Scan()
	if err == nil {
		t.Fatal("wanted the cache write to fail, so the finding is about a scan that reports an error")
	}
	if len(store.Items()) != 1 {
		t.Fatalf("the scan found %d items but published %d: a failed cache write emptied the library",
			stats.Items, len(store.Items()))
	}
	if store.Count() != 1 {
		t.Fatalf("Count = %d, want 1", store.Count())
	}
}
