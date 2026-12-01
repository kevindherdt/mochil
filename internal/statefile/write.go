package statefile

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteOptions keeps each caller's existing on-disk shape instead of flattening them together: the
// catalogue stores write compact JSON into 0755 directories, while the override and kOSync stores
// write indented JSON into 0750 directories with 0600 files. Those differences are deliberate (one is
// read by hand when debugging, the others hold credentials), so the shared helper takes them as
// parameters rather than picking one shape for everybody.
type WriteOptions struct {
	DirPerm  os.FileMode // directory created when missing; 0755 when zero
	FilePerm os.FileMode // applied to the temp file when non-zero
	Indent   string      // json indent; empty means compact
	Prefix   string      // temp-file prefix, so a stray file names its writer
}

// WriteJSON replaces path with value atomically: the bytes go to a dot-prefixed temp file in the same
// directory, are flushed to the platter, and only then renamed over the target. A rename can be
// durable while the data pages are not, which is how a crash leaves a zero-length file that the
// decoder refuses to start on — so the Sync comes before the rename, and the directory is synced after
// it so the rename itself is not the thing lost.
//
// This is the only place in the module that may call os.CreateTemp for state; TestStateWritesGoThrough
// ThisHelper fails if a sixth hand-copied version appears, because the failure mode above is exactly the
// kind of bug that gets fixed in one copy and silently left in the others.
func WriteJSON(path string, value any, options WriteOptions) error {
	if path == "" {
		return nil
	}
	dirPerm := options.DirPerm
	if dirPerm == 0 {
		dirPerm = 0o755
	}
	prefix := options.Prefix
	if prefix == "" {
		prefix = ".state-*"
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(dir, prefix)
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if options.FilePerm != 0 {
		if err := temporary.Chmod(options.FilePerm); err != nil {
			temporary.Close()
			return err
		}
	}
	if options.Indent != "" {
		encoder := json.NewEncoder(temporary)
		encoder.SetIndent("", options.Indent)
		if err := encoder.Encode(value); err != nil {
			temporary.Close()
			return err
		}
	} else {
		raw, err := json.Marshal(value)
		if err != nil {
			temporary.Close()
			return err
		}
		if _, err := temporary.Write(raw); err != nil {
			temporary.Close()
			return err
		}
	}
	// Flush before the rename: a rename can be durable while the data pages are not.
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

// syncDirectory makes a rename within dir durable. Directories cannot be opened for write on every
// filesystem this runs on, so a read-only open is enough to fsync the entry.
func syncDirectory(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}
