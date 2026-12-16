package transcode

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// A long encode's directory can hold thousands of finished segments. The watcher must poll the next expected
// segment instead of re-reading and sorting the whole directory 40 times a second, and it must still notice the
// next segment landing and wake its waiters.
func TestWatcherDoesNotRescanTheWholeSegmentDirectory(t *testing.T) {
	directory := t.TempDir()
	const total = 10000
	for i := 0; i < total; i++ {
		if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("seg%05d.m4s", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const timescale = 1000
	init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(0, timescale)))))
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), init, 0o600); err != nil {
		t.Fatal(err)
	}
	current := &session{directory: directory}
	current.resetTimeline(total)

	previousDirectory, previousStat := readDirectory, statFile
	var directoryCalls, statCalls atomic.Int32
	readDirectory = func(dir string) ([]os.DirEntry, error) {
		directoryCalls.Add(1)
		return previousDirectory(dir)
	}
	statFile = func(name string) (os.FileInfo, error) {
		statCalls.Add(1)
		return previousStat(name)
	}
	defer func() {
		readDirectory = previousDirectory
		statFile = previousStat
	}()

	woke := current.waitChannel()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		watchSegments(ctx, current, 2)
		close(done)
	}()
	time.Sleep(150 * time.Millisecond)
	earlyStats := statCalls.Load()
	time.Sleep(150 * time.Millisecond)
	laterStats := statCalls.Load()
	cancel()
	<-done
	if got := directoryCalls.Load(); got != 0 {
		t.Fatalf("watcher rescanned the segment directory %d times while waiting for the next segment", got)
	}
	if laterStats <= earlyStats {
		t.Fatalf("watcher stat count stayed at %d between 150 ms and 300 ms; the per-tick probe is not polling", laterStats)
	}
	if got := laterStats; got < 8 || got > 100 {
		t.Fatalf("watcher made %d stat calls over 300 ms, want a bounded per-tick poll", got)
	}

	// The probe must be live: a new next segment has to be noticed, shifted and wake the session.
	next := filepath.Join(directory, fmt.Sprintf("seg%05d.m4s", total))
	if err := os.WriteFile(next, fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() {
		watchSegments(ctx, current, 2)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()
	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("watcher did not wake when the next segment appeared")
	}
	seg, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tfdtValue(seg), uint64(total*2*timescale); got != want {
		t.Fatalf("newly landed segment tfdt = %d, want %d", got, want)
	}
}
