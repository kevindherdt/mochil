package opf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regenerating a sidecar rebuilds it from the fields Mochil models, so a Calibre custom column, the manifest and the
// original uuid are lost — which is why the file it replaces is copied aside first. Copying on every save wrote the
// generated file from save one over that copy, so the second edit was the one that destroyed the original.
func TestOnlyTheFirstSaveKeepsTheOriginalSidecarAside(t *testing.T) {
	directory := t.TempDir()
	book := filepath.Join(directory, "Book.epub")
	if err := os.WriteFile(book, []byte("book"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := `<package><metadata><dc:title xmlns:dc="http://purl.org/dc/elements/1.1/">Book</dc:title>` +
		`<meta name="calibre:user_metadata:#pages" content="{&quot;num&quot;:412}"/></metadata></package>`
	target := SidecarPath(book)
	if err := os.WriteFile(target, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := WriteBeside(book, Metadata{Title: "Book One", Authors: []string{"Author"}}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteBeside(book, Metadata{Title: "Book One, edited", Authors: []string{"Author"}}, true); err != nil {
		t.Fatal(err)
	}

	backup, err := os.ReadFile(target + ".bak")
	if err != nil {
		t.Fatalf("no copy of the original sidecar was kept: %v", err)
	}
	if !strings.Contains(string(backup), "calibre:user_metadata") {
		t.Fatalf("the copy of the original was replaced by the generated file:\n%s", backup)
	}
	if strings.Contains(string(backup), "Book One, edited") {
		t.Fatal("the backup is the regenerated sidecar, not the original")
	}
}
