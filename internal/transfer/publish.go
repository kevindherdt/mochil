package transfer

import (
	"errors"
	"os"
)

// publishByRename moves a complete, verified temporary onto a target that must not already exist. The existence check
// and rename cannot be one atomic step without hard links; the caller checks every target before copying and this
// check refuses an existing destination before replacing it.
func publishByRename(temporary, target string) error {
	switch _, err := os.Lstat(target); {
	case err == nil:
		return errors.New("a file with that name appeared in the other library")
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	return os.Rename(temporary, target)
}
