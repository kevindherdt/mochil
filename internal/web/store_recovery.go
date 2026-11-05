package web

import (
	"fmt"
	"log/slog"
	"os"
	"time"
)

// openRecovering opens a state store. When the file cannot be read (cut off by a full disk or an unclean shutdown),
// it moves the file aside as <name>.corrupt-<time> and opens the store empty once, so a damaged play queue or progress
// file does not keep the whole server from starting. Nothing is deleted: the damaged file stays for recovery.
// Accounts do not use this: silently starting without them would be worse than refusing to start.
func openRecovering[T any](name, path string, open func() (T, error)) (T, error) {
	store, err := open()
	if err == nil || path == "" {
		return store, err
	}
	if _, statErr := os.Stat(path); statErr != nil {
		return store, err
	}
	aside := fmt.Sprintf("%s.corrupt-%s", path, time.Now().UTC().Format("20060102T150405"))
	if renameErr := os.Rename(path, aside); renameErr != nil {
		return store, err
	}
	slog.Error("state file could not be read; moved aside and started empty", "store", name, "file", path, "moved_to", aside, "error", err)
	return open()
}
