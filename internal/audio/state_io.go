package audio

import (
	"mochil/internal/statefile"
)

const maximumAudioStateBytes = 4 << 20

func decodeAudioState(path string, target any) error {
	return statefile.DecodeJSON(path, maximumAudioStateBytes, target)
}

// saveAudioState shares the decoder's byte bound and replaces only a complete,
// synced temporary file through statefile.WriteJSONBounded. Stores retain ownership of
// locking and rollback.
func saveAudioState(path, temporaryPattern string, maximumBytes int64, value any) error {
	return statefile.WriteJSONBounded(path, value, maximumBytes, statefile.WriteOptions{
		Prefix:  temporaryPattern,
		DirPerm: 0o750,
	})
}
