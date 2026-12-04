package vaultwriter

import (
	"errors"
	"testing"
)

// A name Obsidian cannot index is a note that silently does not exist for the rest of the vault, so the writer
// refuses it up front rather than creating a page only Mochil can see.
func TestWriterRefusesNamesObsidianCannotAddress(t *testing.T) {
	root := t.TempDir()
	writer, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = writer.CreateFolder("Notes"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"Notes/what?.md",     // the Windows set
		"Notes/a:b.md",       //
		"Notes/a|b.md",       //
		"Notes/a\\b.md",      //
		"Notes/a#b.md",       // wikilink syntax
		"Notes/a^b.md",       //
		"Notes/a[b].md",      //
		"Notes/bell\x07.md",  // control characters
		"Notes/CON.md",       // reserved on Windows regardless of extension
		"Notes/lpt9.md",      //
		"Notes/CON.tar.md",   // the device name is reserved before the first dot, not the last
		"Notes/com1.note.md", //
	} {
		if _, err := writer.CreatePage(name, []byte("x")); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("%q was written: %v", name, err)
		}
	}
	// A trailing space or dot is trimmed from the whole path, but not from a component in the middle of one.
	for _, folder := range []string{"Notes/name.", "Notes/name /child", "Notes/name./child", "Notes/nul"} {
		if err := writer.CreateFolder(folder); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("folder %q was created: %v", folder, err)
		}
	}

	// Ordinary names still pass, including the punctuation a title tends to carry.
	if _, err := writer.CreatePage("Notes/Why the sea is salt (a note).md", []byte("x")); err != nil {
		t.Fatalf("an ordinary name was refused: %v", err)
	}
	if err := writer.MoveFolder("Notes", "Notes/what?"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("rename to an unaddressable folder: %v", err)
	}
}

// An existing name stays reachable even when it breaks the rules above: the check is on names being chosen.
func TestWriterStillReadsAnExistingAwkwardName(t *testing.T) {
	root := t.TempDir()
	writer, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.CreateFolder("Notes"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.CreatePage("Notes/plain.md", []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := writer.CreateFolder("Notes/has space"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.CreatePage("Notes/has space/inner.md", []byte("kept")); err != nil {
		t.Fatalf("a folder with a space was refused: %v", err)
	}
}
