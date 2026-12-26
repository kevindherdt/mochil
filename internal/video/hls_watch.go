package video

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type hlsSession struct {
	key        string
	directory  string
	restartMu  sync.Mutex
	mu         sync.Mutex
	process    *exec.Cmd
	jobKey     string
	lastUsed   time.Time
	failed     error
	failures   int
	retryAfter time.Time
	done       bool
	start      int

	notifyMu sync.Mutex
	notifyCh chan struct{}
}

// wake notifies every goroutine blocked in waitChannel that something about
// this session changed (a segment landed, or the job finished/failed), so
// Open() can react immediately instead of waiting for its next poll tick.
func (h *hlsSession) wake() {
	h.notifyMu.Lock()
	old := h.notifyCh
	h.notifyCh = nil
	h.notifyMu.Unlock()
	if old != nil {
		close(old)
	}
}

// waitChannel returns a channel that is closed the next time wake() runs.
func (h *hlsSession) waitChannel() chan struct{} {
	h.notifyMu.Lock()
	defer h.notifyMu.Unlock()
	if h.notifyCh == nil {
		h.notifyCh = make(chan struct{})
	}
	return h.notifyCh
}

// readyVideoFile reports whether name exists as a non-empty file. Tests swap
// statVideoFile to count the watcher's per-tick probes.
func readyVideoFile(name string) bool {
	info, err := statVideoFile(name)
	return err == nil && info.Size() > 0
}

// readyVideoSegmentName returns the segment file for index if ffmpeg has
// finished writing it. Video encodes use MPEG-TS, but the store and remote
// session also accept fMP4 segments, so both names are checked.
func readyVideoSegmentName(directory string, index int) string {
	name := fmt.Sprintf("seg%05d.ts", index)
	if readyVideoFile(filepath.Join(directory, name)) {
		return name
	}
	name = fmt.Sprintf("seg%05d.m4s", index)
	if readyVideoFile(filepath.Join(directory, name)) {
		return name
	}
	return ""
}

// watchState reads the session generation markers under the session lock so a
// tick cannot race a seek or restart rewriting them.
func (h *hlsSession) watchState() (string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.jobKey, h.start
}

// watchHLSSegments runs alongside an active ffmpeg encode. ffmpeg writes
// segment files directly to disk outside of our process, so we cannot be
// notified of a new segment the way we would for an in-process writer;
// instead this single goroutine polls the next expected filename on behalf of
// every current and future waiter, and wakes them all the moment it observes
// a change. It never rescans the whole directory, which for a feature-length
// title holds thousands of finished segments.
func watchHLSSegments(stop <-chan struct{}, session *hlsSession) {
	// Segments appear complete (ffmpeg's temp_file + rename), so stat-ing the
	// next expected name is enough to notice progress.
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	jobKey, start := session.watchState()
	next := start
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		currentJob, currentStart := session.watchState()
		if currentJob != "" && currentJob != jobKey {
			// A seek or a restart starts a new encoder on the same session;
			// its first segment is currentStart, which may skip ahead past a
			// gap or go back to a name an earlier run already wrote.
			jobKey, start, next = currentJob, currentStart, currentStart
		} else if currentStart != start {
			start, next = currentStart, currentStart
		}
		changed := false
		for {
			if readyVideoSegmentName(session.directory, next) == "" {
				break
			}
			next++
			changed = true
		}
		if changed {
			session.wake()
		}
	}
}
