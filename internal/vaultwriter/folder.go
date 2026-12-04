package vaultwriter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// trashDirectory makes sure the vault's hidden .trash directory exists and
// hands back its path. Obsidian uses the same directory for files it deletes
// itself, so anything Mochil removes stays recoverable in the user's vault
// rather than vanishing.
func (w *Writer) trashDirectory() (string, error) {
	trash := filepath.Join(w.root, ".trash")
	info, err := os.Lstat(trash)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err = os.Mkdir(trash, 0o750); err != nil {
			return "", fmt.Errorf("create vault trash: %w", err)
		}
		if err = syncDirectory(w.root); err != nil {
			return "", err
		}
		return trash, nil
	case err != nil:
		return "", err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return "", ErrInvalidPath
	}
	return trash, nil
}

// TrashFolder moves a whole folder — pages, sub-folders and attachments alike —
// into Obsidian's hidden .trash directory. Rows disappear from the vault but
// nothing is destroyed, and an existing trashed folder is never replaced: a
// numeric suffix is added instead, exactly like TrashPage.
//
// A folder has no content revision to compare against, so the caller cannot be
// protected from a concurrent rename the way a page edit is. The checks here
// still refuse the two dangerous shapes: the vault root itself, and a symlinked
// folder that would take the move outside the vault.
func (w *Writer) TrashFolder(relative string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	source, err := w.resolve(relative, false)
	if err != nil {
		return err
	}
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return ErrInvalidPath
	}
	trash, err := w.trashDirectory()
	if err != nil {
		return err
	}
	base := filepath.Base(source)
	for suffix := 0; suffix < 10_000; suffix++ {
		name := base
		if suffix > 0 {
			name = fmt.Sprintf("%s-%d", base, suffix)
		}
		target := filepath.Join(trash, name)
		if _, statErr := os.Lstat(target); statErr == nil {
			continue
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("trash vault folder: %w", statErr)
		}
		if err = os.Rename(source, target); err != nil {
			return fmt.Errorf("trash vault folder: %w", err)
		}
		if err = syncDirectory(trash); err != nil {
			return err
		}
		return syncDirectory(filepath.Dir(source))
	}
	return ErrExists
}
