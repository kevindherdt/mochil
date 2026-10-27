package video

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// highestContiguousSegment identifies the generated range an active encoder
// can satisfy without restarting at a distant seek position.
func highestContiguousSegment(directory string, start int) int {
	for segment := start; ; segment++ {
		info, err := os.Stat(filepath.Join(directory, fmt.Sprintf("seg%05d.ts", segment)))
		if err != nil || info.Size() == 0 {
			return segment - 1
		}
	}
}

func completePlaylist(name string) bool {
	data, err := os.ReadFile(name)
	return err == nil && strings.Contains(string(data), "#EXT-X-ENDLIST")
}

// evict bounds the persistent segment cache while retaining the conversion
// that just completed and sessions still serving or producing media.
func (s *HLSStore) evict(keepKey string) {
	type entry struct {
		modified  time.Time
		size      int64
		path, key string
	}
	directories, _ := os.ReadDir(s.root)
	entries := make([]entry, 0, len(directories))
	var total int64
	for _, directory := range directories {
		if !directory.IsDir() {
			continue
		}
		path := filepath.Join(s.root, directory.Name())
		var size int64
		_ = filepath.WalkDir(path, func(_ string, item os.DirEntry, err error) error {
			if err == nil && !item.IsDir() {
				if info, statErr := item.Info(); statErr == nil {
					size += info.Size()
				}
			}
			return nil
		})
		info, err := directory.Info()
		if err != nil {
			continue
		}
		modified := info.ModTime()
		s.mu.Lock()
		session := s.sessions[directory.Name()]
		s.mu.Unlock()
		if session != nil {
			session.mu.Lock()
			if session.lastUsed.After(modified) {
				modified = session.lastUsed
			}
			session.mu.Unlock()
		}
		entries = append(entries, entry{modified: modified, size: size, path: path, key: directory.Name()})
		total += size
	}
	if total <= s.maxBytes {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].modified.Before(entries[j].modified) })
	for _, candidate := range entries {
		if total <= s.maxBytes {
			break
		}
		if candidate.key == keepKey {
			continue
		}
		s.mu.Lock()
		session := s.sessions[candidate.key]
		s.mu.Unlock()
		if session != nil {
			session.mu.Lock()
			active := session.process != nil || time.Since(session.lastUsed) < s.readyAfter
			session.mu.Unlock()
			if active {
				continue
			}
		}
		if os.RemoveAll(candidate.path) == nil {
			total -= candidate.size
			s.mu.Lock()
			delete(s.sessions, candidate.key)
			s.mu.Unlock()
		}
	}
}
