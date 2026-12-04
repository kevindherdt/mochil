package statefile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteJSONReplacesTheFileAndCreatesItsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "deeper", "state.json")
	if err := WriteJSON(path, map[string]string{"a": "b"}, WriteOptions{Prefix: ".test-*"}); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	var decoded map[string]string
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded["a"] != "b" {
		t.Fatalf("got %v, want a=b", decoded)
	}
}

func TestWriteJSONHonoursIndentAndFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := WriteJSON(path, map[string]int{"number": 1}, WriteOptions{Prefix: ".test-*", FilePerm: 0o600, Indent: "  "}); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.Contains(string(raw), "\n  \"number\": 1") {
		t.Fatalf("wanted indented JSON, got %q", raw)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
}

// A failed encode must leave the previous file exactly as it was: that is the whole reason the write
// goes to a temp file first. A chan cannot be marshalled, so the helper fails after opening the temp.
func TestWriteJSONLeavesTheOldFileWhenTheValueCannotBeEncoded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := WriteJSON(path, map[string]string{"kept": "yes"}, WriteOptions{Prefix: ".test-*"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := WriteJSON(path, map[string]any{"bad": make(chan int)}, WriteOptions{Prefix: ".test-*"}); err == nil {
		t.Fatal("wanted an encode error, got nil")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.Contains(string(raw), `"kept":"yes"`) {
		t.Fatalf("the failed write damaged the file: %q", raw)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".test-") {
			t.Fatalf("temp file %q survived a failed write", entry.Name())
		}
	}
}

func TestWriteJSONIgnoresAnEmptyPath(t *testing.T) {
	if err := WriteJSON("", map[string]string{"a": "b"}, WriteOptions{}); err != nil {
		t.Fatalf("WriteJSON on an empty path: %v", err)
	}
}

// WriteBytes carries the same guarantees for payloads that are not JSON at all — EPUBs, MP4 fragments,
// images — which is why it exists: those are most of the files still doing the dance by hand.
func TestWriteBytesWritesAnyPayloadIncludingNulBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blob.bin")
	payload := []byte{0x00, 0xff, 'M', 'P', 0x00}
	if err := WriteBytes(path, payload, WriteOptions{Prefix: ".blob-*", FilePerm: 0o600}); err != nil {
		t.Fatalf("WriteBytes: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if string(raw) != string(payload) {
		t.Fatalf("bytes changed: got %v want %v", raw, payload)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
}

// filesStillDoingTheDanceByHand is the ratchet, and it is a list of debt rather than a blessing. Every
// file here writes bytes through temp → Sync → Close → Rename on its own.
//
// What the list buys is that the population stops growing. A new file doing the dance fails this test
// and names itself, which is the point: the failure mode (a rename that outruns the data pages, leaving
// a zero-length file the loader refuses) used to be fixed in one copy and left in the others.
//
// Some entries cannot call this helper without changing their own API or losing a check, and are
// listed deliberately:
//
//   - acquisition/publication_cache.go and enrichment/artwork.go hand the open temp file back to the
//     caller to stream a download or an HTTP body into, then publish it in a separate step
//   - metadata/epub_apply.go, metadata/calibre_apply.go and transcode/tfdt.go hand a file to a zip
//     writer or rewrite an MP4 in place, so the payload is never a []byte in hand
//   - vaultwriter re-reads and re-checks the temp file between writing and renaming, which is exactly
//     the window inside Write(); folding it in would drop the check
var filesStillDoingTheDanceByHand = []string{
	"internal/metadata/epub_apply.go",
	"internal/metadata/calibre_apply.go",
	"internal/acquisition/publication_cache.go",
	"internal/transcode/tfdt.go",
	"internal/enrichment/artwork.go",
	"internal/ingest/embed.go",
	"internal/vaultwriter/writer.go",
}

// TestNoNewHandCopiedStateWrites fails when a file starts doing the temp → Sync → Rename dance itself,
// and also when a file on the list has stopped (so the list cannot quietly rot into fiction).
func TestNoNewHandCopiedStateWrites(t *testing.T) {
	root := filepath.Join("..", "..")
	known := make(map[string]bool, len(filesStillDoingTheDanceByHand))
	for _, path := range filesStillDoingTheDanceByHand {
		known[path] = true
	}
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "build", "graphify-out", "statefile", "artifacts", "otherapps":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		source := string(raw)
		dances := strings.Contains(source, "os.CreateTemp") &&
			strings.Contains(source, "os.Rename") &&
			strings.Contains(source, ".Sync()")
		if !dances {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		found[relative] = true
		if !known[relative] {
			t.Errorf("%s writes state by hand; use statefile.WriteJSON (or extend the helper with a byte form)", relative)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	for path := range known {
		if !found[path] {
			t.Errorf("%s no longer does the dance — remove it from filesStillDoingTheDanceByHand", path)
		}
	}
}
