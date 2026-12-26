package jellyfinsource

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mochil/internal/statefile"
)

// Extracted subtitles live on disk too: a remote file pass can take tens of
// seconds, so a restart must not throw the result away and repeat it. Files are
// keyed by the hashed cache key (connection, item, version, etag, track) under a
// per-connection directory, written atomically, and bounded by the same entry
// and byte limits as the in-memory cache. Oldest files are removed first.

func subtitleCacheKeyConnection(key string) string {
	connectionID, _, _ := strings.Cut(key, "\x00")
	return connectionID
}

func subtitleConnectionDirectoryName(connectionID string) string {
	sum := sha256.Sum256([]byte(connectionID))
	return hex.EncodeToString(sum[:16])
}

func subtitleDiskFileName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:]) + ".vtt"
}

func (s *Service) subtitleDiskPath(key string) (string, bool) {
	root := strings.TrimSpace(s.subtitleCacheDirectory)
	connectionID := subtitleCacheKeyConnection(key)
	if root == "" || connectionID == "" {
		return "", false
	}
	return filepath.Join(root, subtitleConnectionDirectoryName(connectionID), subtitleDiskFileName(key)), true
}

// storeSubtitleExtractionDiskLocked writes one result atomically and then
// evicts the oldest files until the disk cache is back inside both limits. The
// caller must hold subtitleExtractMu.
func (s *Service) storeSubtitleExtractionDiskLocked(key string, data []byte) {
	if len(data) == 0 || len(data) > maximumSubtitleExtractionCacheBytes {
		return
	}
	path, ok := s.subtitleDiskPath(key)
	if !ok {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	if err := statefile.WriteBytes(path, data, statefile.WriteOptions{Prefix: ".subtitle-*", FilePerm: 0o644}); err != nil {
		return
	}
	s.evictSubtitleExtractionDiskLocked(path)
}

// readSubtitleExtractionDisk returns a cached result, refreshing its age so the
// most recently used file is the last one evicted. The caller holds
// subtitleExtractMu.
func (s *Service) readSubtitleExtractionDisk(key string) ([]byte, bool) {
	path, ok := s.subtitleDiskPath(key)
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || len(data) > maximumSubtitleExtractionCacheBytes {
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return data, true
}

func (s *Service) evictSubtitleExtractionDiskLocked(keep string) {
	root := strings.TrimSpace(s.subtitleCacheDirectory)
	if root == "" {
		return
	}
	type entry struct {
		path    string
		size    int64
		modTime time.Time
	}
	var entries []entry
	var total int64
	_ = filepath.WalkDir(root, func(path string, item os.DirEntry, err error) error {
		if err != nil || item.IsDir() || !strings.HasSuffix(item.Name(), ".vtt") {
			return nil
		}
		info, statErr := item.Info()
		if statErr != nil {
			return nil
		}
		entries = append(entries, entry{path: path, size: info.Size(), modTime: info.ModTime()})
		total += info.Size()
		return nil
	})
	sort.Slice(entries, func(a, b int) bool {
		if entries[a].modTime.Equal(entries[b].modTime) {
			return entries[a].path < entries[b].path
		}
		return entries[a].modTime.Before(entries[b].modTime)
	})
	for len(entries) > maximumSubtitleExtractionEntries || total > maximumSubtitleExtractionCacheBytes {
		index := -1
		for candidate, item := range entries {
			if item.path != keep {
				index = candidate
				break
			}
		}
		if index < 0 {
			break
		}
		oldest := entries[index]
		entries = append(entries[:index], entries[index+1:]...)
		if os.Remove(oldest.path) == nil {
			total -= oldest.size
		}
	}
}

// removeSubtitleExtractionConnection forgets one connection's in-memory
// entries and removes every file it wrote to disk. Called when the connection
// is removed (or its account is deleted).
func (s *Service) removeSubtitleExtractionConnection(connectionID string) {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" {
		return
	}
	s.subtitleExtractMu.Lock()
	defer s.subtitleExtractMu.Unlock()
	prefix := connectionID + "\x00"
	if len(s.subtitleExtractCache) > 0 {
		remaining := make(map[string]subtitleCacheEntry, len(s.subtitleExtractCache))
		order := make([]string, 0, len(s.subtitleExtractOrder))
		bytesUsed := 0
		seen := map[string]bool{}
		for _, key := range s.subtitleExtractOrder {
			if strings.HasPrefix(key, prefix) {
				continue
			}
			if entry, ok := s.subtitleExtractCache[key]; ok {
				remaining[key] = entry
				order = append(order, key)
				bytesUsed += len(entry.data)
				seen[key] = true
			}
		}
		for key, entry := range s.subtitleExtractCache {
			if strings.HasPrefix(key, prefix) || seen[key] {
				continue
			}
			remaining[key] = entry
			order = append(order, key)
			bytesUsed += len(entry.data)
		}
		s.subtitleExtractCache = remaining
		s.subtitleExtractOrder = order
		s.subtitleExtractBytes = bytesUsed
	}
	root := strings.TrimSpace(s.subtitleCacheDirectory)
	if root != "" {
		_ = os.RemoveAll(filepath.Join(root, subtitleConnectionDirectoryName(connectionID)))
	}
}
