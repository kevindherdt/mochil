package vaultwriter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTrashFolderMovesTheWholeTreeIntoTheVaultTrash(t *testing.T) {
	root := t.TempDir()
	writer, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"Archive", "Archive/2025"} {
		if err = writer.CreateFolder(folder); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = writer.CreatePage("Archive/a.md", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if _, err = writer.CreatePage("Archive/2025/b.md", []byte("two")); err != nil {
		t.Fatal(err)
	}
	if err = writer.TrashFolder("Archive"); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "Archive")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("folder still visible: %v", err)
	}
	// Everything travels together, so a recovery is one move back.
	for _, path := range []string{".trash/Archive/a.md", ".trash/Archive/2025/b.md"} {
		if _, err = os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			t.Fatalf("%s missing from trash: %v", path, err)
		}
	}
}

func TestTrashFolderNeverReplacesAnAlreadyTrashedFolder(t *testing.T) {
	root := t.TempDir()
	writer, _ := New(root)
	for _, name := range []string{"Drafts", "Drafts/keep.md"} {
		if name == "Drafts" {
			if err := writer.CreateFolder(name); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if _, err := writer.CreatePage(name, []byte("first")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.TrashFolder("Drafts"); err != nil {
		t.Fatal(err)
	}
	// A second folder with the same name must land beside the first, not on it.
	if err := writer.CreateFolder("Drafts"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.CreatePage("Drafts/second.md", []byte("second")); err != nil {
		t.Fatal(err)
	}
	if err := writer.TrashFolder("Drafts"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".trash/Drafts/keep.md", ".trash/Drafts-1/second.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			t.Fatalf("%s missing: %v", path, err)
		}
	}
}

func TestTrashFolderRefusesTheRootAPageAndHiddenPaths(t *testing.T) {
	root := t.TempDir()
	writer, _ := New(root)
	if _, err := writer.CreatePage("Note.md", []byte("body")); err != nil {
		t.Fatal(err)
	}
	if err := writer.CreateFolder("Folder"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", ".", "..", "Note.md", ".obsidian", "Folder/../../escape"} {
		if err := writer.TrashFolder(path); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("%q error = %v, want ErrInvalidPath", path, err)
		}
	}
	// The refusals leave the vault exactly as it was.
	if _, err := os.Stat(filepath.Join(root, "Note.md")); err != nil {
		t.Fatalf("page was disturbed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Folder")); err != nil {
		t.Fatalf("folder was disturbed: %v", err)
	}
}
