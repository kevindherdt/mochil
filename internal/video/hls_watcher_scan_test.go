package video

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func writeVideoSegments(t *testing.T, directory string, first, count int) {
	t.Helper()
	base := filepath.Join(directory, ".segment-base")
	if err := os.WriteFile(base, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		name := filepath.Join(directory, fmt.Sprintf("seg%05d.ts", first+i))
		if err := os.Link(base, name); err != nil {
			if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = os.Remove(base)
}

func swapVideoWatcherProbes(t *testing.T) (directoryCalls, statCalls *atomic.Int32) {
	t.Helper()
	previousDirectory, previousStat := readVideoDirectory, statVideoFile
	directoryCalls, statCalls = new(atomic.Int32), new(atomic.Int32)
	readVideoDirectory = func(name string) ([]os.DirEntry, error) {
		directoryCalls.Add(1)
		return previousDirectory(name)
	}
	statVideoFile = func(name string) (os.FileInfo, error) {
		statCalls.Add(1)
		return previousStat(name)
	}
	t.Cleanup(func() {
		readVideoDirectory = previousDirectory
		statVideoFile = previousStat
	})
	return directoryCalls, statCalls
}

// A long movie leaves thousands of finished segments in the directory. The
// watcher must probe the next expected segment instead of listing the whole
// directory 40 times a second, while still waking waiters promptly.
func TestHLSSegmentWatcherDoesNotListDirectoryEveryTick(t *testing.T) {
	directory := t.TempDir()
	const total = 12000
	writeVideoSegments(t, directory, 0, total)
	session := &hlsSession{directory: directory, jobKey: "job"}
	session.start = total

	directoryCalls, statCalls := swapVideoWatcherProbes(t)
	woke := session.waitChannel()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		watchHLSSegments(stop, session)
		close(done)
	}()
	time.Sleep(150 * time.Millisecond)
	earlyDir, earlyStat := directoryCalls.Load(), statCalls.Load()
	time.Sleep(300 * time.Millisecond)
	lateDir, lateStat := directoryCalls.Load(), statCalls.Load()
	close(stop)
	<-done
	if lateDir != earlyDir || lateDir != 0 {
		t.Fatalf("watcher listed the segment directory %d times (%d while idle 300ms) with 12000 finished segments", lateDir, lateDir-earlyDir)
	}
	if lateStat <= earlyStat {
		t.Fatalf("watcher stat count stayed at %d between 150ms and 450ms; the per-tick probe is not live", lateStat)
	}
	if probes := lateStat - earlyStat; probes < 8 || probes > 100 {
		t.Fatalf("watcher made %d stat probes over 300ms, want a bounded per-tick poll", probes)
	}
	t.Logf("12000 segments: ReadDir=%d idle300ms=%d statProbes300ms=%d", lateDir, lateDir-earlyDir, lateStat-earlyStat)

	// The next segment landing must wake waiters promptly.
	stop = make(chan struct{})
	done = make(chan struct{})
	go func() {
		watchHLSSegments(stop, session)
		close(done)
	}()
	defer func() {
		close(stop)
		<-done
	}()
	if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("seg%05d.ts", total)), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("watcher did not wake when the next segment appeared")
	}
}

func TestHLSSegmentWatcherWakesAfterSeekAndRestart(t *testing.T) {
	directory := t.TempDir()
	session := &hlsSession{directory: directory, jobKey: "job-1"}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		watchHLSSegments(stop, session)
		close(done)
	}()
	defer func() {
		close(stop)
		<-done
	}()

	// Seek: the encoder restarts at segment 30, leaving a gap in the
	// numbering. The watcher must expect 30 rather than 0 or 1.
	session.mu.Lock()
	session.start, session.jobKey = 30, "job-2"
	session.mu.Unlock()
	woke := session.waitChannel()
	if err := os.WriteFile(filepath.Join(directory, "seg00030.ts"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("watcher did not wake for the first segment after a seek")
	}

	// Restart at the same start segment after a failure: ffmpeg rewrites the
	// same name, so only the new generation tells the watcher to look again.
	session.mu.Lock()
	session.start, session.jobKey = 30, "job-3"
	session.mu.Unlock()
	woke = session.waitChannel()
	if err := os.WriteFile(filepath.Join(directory, "seg00030.ts"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("watcher did not wake for a restarted encode reusing the same segment name")
	}

	// Restart from zero with the old directory reused: the expected next
	// segment must go back to 0 instead of staying at 31.
	session.mu.Lock()
	session.start, session.jobKey = 0, "job-4"
	session.mu.Unlock()
	woke = session.waitChannel()
	if err := os.WriteFile(filepath.Join(directory, "seg00000.ts"), []byte("z"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("watcher did not reset its expected segment after a restart from zero")
	}
}

func TestRemoteSegmentWatcherDoesNotListDirectoryEveryTick(t *testing.T) {
	directory := t.TempDir()
	const total = 12000
	writeVideoSegments(t, directory, 0, total)

	directoryCalls, statCalls := swapVideoWatcherProbes(t)
	session := &RemoteHLS{directory: directory, generation: 1, start: total}
	woke := session.waitChannel()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		watchRemoteSegments(stop, session.directory, session.wake, session.watchState)
		close(done)
	}()
	time.Sleep(150 * time.Millisecond)
	earlyDir, earlyStat := directoryCalls.Load(), statCalls.Load()
	time.Sleep(300 * time.Millisecond)
	lateDir, lateStat := directoryCalls.Load(), statCalls.Load()
	close(stop)
	<-done
	if lateDir != earlyDir || lateDir != 0 {
		t.Fatalf("remote watcher listed the segment directory %d times (%d while idle 300ms) with 12000 finished segments", lateDir, lateDir-earlyDir)
	}
	if lateStat <= earlyStat {
		t.Fatalf("remote watcher stat count stayed at %d between 150ms and 450ms; the per-tick probe is not live", lateStat)
	}
	if probes := lateStat - earlyStat; probes < 8 || probes > 100 {
		t.Fatalf("remote watcher made %d stat probes over 300ms, want a bounded per-tick poll", probes)
	}
	t.Logf("12000 segments: ReadDir=%d idle300ms=%d statProbes300ms=%d", lateDir, lateDir-earlyDir, lateStat-earlyStat)

	stop = make(chan struct{})
	done = make(chan struct{})
	go func() {
		watchRemoteSegments(stop, session.directory, session.wake, session.watchState)
		close(done)
	}()
	defer func() {
		close(stop)
		<-done
	}()
	if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("seg%05d.ts", total)), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("remote watcher did not wake when the next segment appeared")
	}
}

func TestRemoteSegmentWatcherWakesWhenInitFileArrives(t *testing.T) {
	directory := t.TempDir()
	session := &RemoteHLS{directory: directory, generation: 1}
	woke := session.waitChannel()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		watchRemoteSegments(stop, session.directory, session.wake, session.watchState)
		close(done)
	}()
	defer func() {
		close(stop)
		<-done
	}()
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), []byte("init"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("remote watcher did not wake when init.mp4 appeared")
	}
}

func TestRemoteSegmentWatcherWakesAfterSeekAndRestart(t *testing.T) {
	directory := t.TempDir()
	session := &RemoteHLS{directory: directory, generation: 1}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		watchRemoteSegments(stop, session.directory, session.wake, session.watchState)
		close(done)
	}()
	defer func() {
		close(stop)
		<-done
	}()

	// Seek to segment 30. The old run's segments 0.. exist, but the new one
	// starts at 30.
	session.mu.Lock()
	session.generation, session.start = 2, 30
	session.mu.Unlock()
	woke := session.waitChannel()
	if err := os.WriteFile(filepath.Join(directory, "seg00030.ts"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("remote watcher did not wake for the first segment after a seek")
	}

	// Restart on the same start segment reusing the same name: a new
	// generation must re-check it.
	session.mu.Lock()
	session.generation, session.start = 3, 30
	session.mu.Unlock()
	woke = session.waitChannel()
	if err := os.WriteFile(filepath.Join(directory, "seg00030.ts"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("remote watcher did not wake for a restarted encode reusing the same segment name")
	}

	// Restart from zero after a later seek: expected next goes back to 0.
	session.mu.Lock()
	session.generation, session.start = 4, 0
	session.mu.Unlock()
	woke = session.waitChannel()
	if err := os.WriteFile(filepath.Join(directory, "seg00000.ts"), []byte("z"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("remote watcher did not reset its expected segment after a restart from zero")
	}
}
