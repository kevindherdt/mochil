package transcode

import (
	"os"
	"path/filepath"
	"sort"
	"time"
)

func (e *Engine) evict(keepKey string) {
	type cached struct {
		key, path string
		size      int64
		used      time.Time
	}
	directories, _ := os.ReadDir(e.root)
	entries := make([]cached, 0, len(directories))
	var total int64
	for _, directory := range directories {
		if !directory.IsDir() {
			continue
		}
		path := filepath.Join(e.root, directory.Name())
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
		used := info.ModTime()
		e.mu.Lock()
		current := e.sessions[directory.Name()]
		e.mu.Unlock()
		if current != nil {
			current.mu.Lock()
			if current.lastUsed.After(used) {
				used = current.lastUsed
			}
			current.mu.Unlock()
		}
		entries = append(entries, cached{directory.Name(), path, size, used})
		total += size
	}
	if total <= e.maxBytes {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].used.Before(entries[j].used) })
	for _, candidate := range entries {
		if total <= e.maxBytes {
			break
		}
		if candidate.key == keepKey {
			continue
		}
		e.mu.Lock()
		current := e.sessions[candidate.key]
		e.mu.Unlock()
		if current != nil {
			current.mu.Lock()
			protected := current.jobKey != "" || time.Since(current.lastUsed) < e.readyAfter
			current.mu.Unlock()
			if protected {
				continue
			}
		}
		if os.RemoveAll(candidate.path) == nil {
			total -= candidate.size
			e.mu.Lock()
			delete(e.sessions, candidate.key)
			e.mu.Unlock()
		}
	}
}
