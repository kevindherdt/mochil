package statefile

import (
	"encoding/json"
	"errors"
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

// WriteJSON writes value as JSON through Write. Compact unless Indent is set.
func WriteJSON(path string, value any, options WriteOptions) error {
	return Write(path, options, func(writer *os.File) error {
		if options.Indent == "" {
			raw, err := json.Marshal(value)
			if err != nil {
				return err
			}
			_, err = writer.Write(raw)
			return err
		}
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", options.Indent)
		return encoder.Encode(value)
	})
}

// WriteJSONBounded is WriteJSON for values whose encoded form must stay under a size cap. The cap is
// enforced while encoding, so an oversized value cannot replace a good file with a bad one.
func WriteJSONBounded(path string, value any, maximumBytes int64, options WriteOptions) error {
	return Write(path, options, func(writer *os.File) error {
		return EncodeJSON(writer, maximumBytes, value, options.Indent != "")
	})
}

// WriteBytes writes data through Write.
func WriteBytes(path string, data []byte, options WriteOptions) error {
	return Write(path, options, func(writer *os.File) error {
		_, err := writer.Write(data)
		return err
	})
}

// Write replaces path atomically: the payload is streamed into a dot-prefixed temp file in the same
// directory, flushed to the platter, and only then renamed over the target. A rename can be durable
// while the data pages are not, which is how a crash leaves a zero-length file the loader refuses to
// start on — so the Sync comes before the rename, and the directory is synced after it so the rename
// itself is not the thing lost.
//
// The payload is streamed rather than buffered on purpose. Encoding a whole store into memory first
// doubles the write cost and makes it scale with total store size; internal/annotations and
// internal/catalog have tests that measure exactly that, and they are what caught it.
//
// This is the only place in the module that may perform that dance for state. Files that still do it by
// hand are listed in filesStillDoingTheDanceByHand in the package's test; TestNoNewHandCopiedStateWrites
// fails when the list grows and when a listed file stops.
func Write(path string, options WriteOptions, emit func(*os.File) error) error {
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
	if err := emit(temporary); err != nil {
		temporary.Close()
		return err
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
	return SyncDirectory(dir)
}

// SyncFile flushes a file whose bytes were produced outside Go — an ffmpeg image or cue PNG —
// before that file is renamed into place and trusted by a reader.
func SyncFile(path string) error {
	handle, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer handle.Close()
	if err := handle.Sync(); err != nil && !errors.Is(err, os.ErrInvalid) {
		return err
	}
	return nil
}

// SyncDirectory makes a rename within dir durable. Directories cannot be opened for write on every
// filesystem this runs on, so a read-only open is enough to fsync the entry.
func SyncDirectory(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	if err := handle.Sync(); err != nil && !errors.Is(err, os.ErrInvalid) {
		return err
	}
	return nil
}
