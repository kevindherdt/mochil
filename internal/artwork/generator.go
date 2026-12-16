package artwork

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mochil/internal/jobs"
	"mochil/internal/statefile"
)

// Generator owns bounded FFmpeg image jobs and a disposable LRU cache. Media
// modules supply only extraction arguments and stable content keys.
type Generator struct {
	root, command string
	maxBytes      int64
	pool          *jobs.Pool
	// syncFile and syncDirectory are seams for the durability tests; production uses statefile's.
	syncFile      func(string) error
	syncDirectory func(string) error

	// total is what the .jpg files in root occupy, maintained as files land and are evicted. Without it
	// every finished image job walked the whole cache directory — a 512 MB cache of ~320 px previews
	// holds tens of thousands of files, and scrubbing a timeline issues a burst of them.
	evictMu sync.Mutex
	total   int64
	// seeded records whether total came from a successful walk; a failed walk leaves the next eviction
	// to measure again rather than trusting a zero.
	seeded bool
}

func NewGenerator(root, command string, maxBytes int64, workers int) (*Generator, error) {
	resolved, err := exec.LookPath(command)
	if err != nil {
		return nil, err
	}
	if workers < 1 || workers > 4 {
		workers = 2
	}
	if maxBytes <= 0 {
		maxBytes = 1 << 30
	}
	if err = os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	generator := &Generator{
		root: root, command: resolved, maxBytes: maxBytes, pool: jobs.New(workers, 64),
		syncFile: statefile.SyncFile, syncDirectory: statefile.SyncDirectory,
	}
	generator.total, generator.seeded = generator.measure()
	return generator, nil
}

func (g *Generator) flushFile(path string) error {
	if g.syncFile != nil {
		return g.syncFile(path)
	}
	return statefile.SyncFile(path)
}

func (g *Generator) flushDirectory(dir string) error {
	if g.syncDirectory != nil {
		return g.syncDirectory(dir)
	}
	return statefile.SyncDirectory(dir)
}

func (g *Generator) Image(file *os.File, key string, args ...string) (string, error) {
	if file == nil || key == "" {
		return "", errors.New("artwork input is unavailable")
	}
	defer file.Close()
	target := filepath.Join(g.root, key+".jpg")
	if info, err := os.Stat(target); err == nil && info.Size() > 0 {
		_ = os.Chtimes(target, time.Now(), time.Now())
		return target, nil
	}
	err := g.pool.Do(context.Background(), key, func(parent context.Context) error {
		if info, statErr := os.Stat(target); statErr == nil && info.Size() > 0 {
			_ = os.Chtimes(target, time.Now(), time.Now())
			return nil
		}
		// ffmpeg writes the image itself, so reserve a unique name here and let it overwrite that empty file.
		reserved, createErr := os.CreateTemp(g.root, "."+key+"-*.tmp")
		if createErr != nil {
			return createErr
		}
		temporary := reserved.Name()
		if closeErr := reserved.Close(); closeErr != nil {
			_ = os.Remove(temporary)
			return closeErr
		}
		defer os.Remove(temporary)
		ctx, cancel := context.WithTimeout(parent, 30*time.Second)
		defer cancel()
		arguments := append([]string{"-v", "error", "-nostdin", "-y"}, args...)
		arguments = append(arguments, "-f", "image2", temporary)
		command := exec.CommandContext(ctx, g.command, arguments...)
		command.ExtraFiles = []*os.File{file}
		if output, commandErr := command.CombinedOutput(); commandErr != nil {
			_ = os.Remove(temporary)
			message := strings.TrimSpace(string(output))
			if message == "" {
				message = commandErr.Error()
			}
			return errors.New(message)
		}
		// Flush ffmpeg's bytes before the rename, then make the rename itself durable.
		if syncErr := g.flushFile(temporary); syncErr != nil {
			_ = os.Remove(temporary)
			return syncErr
		}
		if renameErr := os.Rename(temporary, target); renameErr != nil {
			_ = os.Remove(temporary)
			return renameErr
		}
		if syncErr := g.flushDirectory(g.root); syncErr != nil {
			return syncErr
		}
		if got, statErr := os.Stat(target); statErr == nil {
			g.evict(target, got.Size())
		} else {
			g.evict(target, 0)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return target, nil
}

func (g *Generator) Close() { g.pool.Close() }

// measure totals the .jpg files in the cache root. It is the only place that reads the directory in the
// steady state: once at startup, and again only when the running total says the cap was crossed.
func (g *Generator) measure() (int64, bool) {
	entries, err := os.ReadDir(g.root)
	if err != nil {
		return 0, false
	}
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jpg" {
			continue
		}
		if info, e := entry.Info(); e == nil {
			total += info.Size()
		}
	}
	return total, true
}

// evict accounts for a newly written file and, only if the cache is over its cap, walks it once to
// delete the oldest entries down to a low-water mark. Evicting to the mark rather than to the cap is
// what keeps a burst of previews from walking the directory on every frame.
func (g *Generator) evict(keep string, added int64) {
	g.evictMu.Lock()
	defer g.evictMu.Unlock()
	if !g.seeded {
		g.total, g.seeded = g.measure()
	}
	g.total += added
	if g.total <= g.maxBytes {
		return
	}
	type cached struct {
		path     string
		size     int64
		modified time.Time
	}
	entries, err := os.ReadDir(g.root)
	if err != nil {
		return
	}
	files := make([]cached, 0, len(entries))
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jpg" {
			continue
		}
		info, e := entry.Info()
		if e != nil {
			continue
		}
		files = append(files, cached{filepath.Join(g.root, entry.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	// The walk is authoritative: it also absorbs files another process added or removed.
	g.total = total
	if total <= g.maxBytes {
		return
	}
	lowWater := g.maxBytes - g.maxBytes/10
	sort.Slice(files, func(i, j int) bool { return files[i].modified.Before(files[j].modified) })
	for _, file := range files {
		if g.total <= lowWater {
			break
		}
		if file.path == keep {
			continue
		}
		if os.Remove(file.path) == nil {
			g.total -= file.size
		}
	}
}
