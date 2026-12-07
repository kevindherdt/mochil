package transcode

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// A seek restarts ffmpeg on the same session. The timeline offset came from the first seek's start segment and the
// "already shifted" set from its file names, so a second seek shifted the new segments by the old offset (or, for a
// name the first run had handled, not at all) and the player saw timestamps that disagreed with the manifest.
func TestASecondSeekIsShiftedByItsOwnOffset(t *testing.T) {
	directory := t.TempDir()
	const timescale = 44100
	const segmentSeconds = 2
	init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(0, timescale)))))
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), init, 0o600); err != nil {
		t.Fatal(err)
	}
	current := &session{directory: directory}

	first := filepath.Join(directory, "seg00005.m4s")
	current.start = 5
	current.resetTimeline(current.start)
	// The reset runs before the new encode writes anything (see Engine.start); the fragment lands after it.
	if err := os.WriteFile(first, fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}
	shiftNewSegments(current, segmentSeconds)
	if got, want := tfdtValue(mustRead(t, first)), uint64(5*segmentSeconds*timescale); got != want {
		t.Fatalf("first seek: tfdt = %d, want %d", got, want)
	}

	// The viewer seeks again, earlier. The same session restarts, and ffmpeg writes a zero-clock segment.
	second := filepath.Join(directory, "seg00003.m4s")
	current.start = 3
	current.resetTimeline(current.start)
	if err := os.WriteFile(second, fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}
	shiftNewSegments(current, segmentSeconds)
	if got, want := tfdtValue(mustRead(t, second)), uint64(3*segmentSeconds*timescale); got != want {
		t.Fatalf("second seek: tfdt = %d, want %d (the first seek's offset was reused)", got, want)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The segment watcher is cancelled with stopWatch but never joined, so its last tick can still be running when a seek
// restarts the encode on the same session. That tick reads the start segment the previous run began at, while the
// restart writes the new one; both have to sit under the same lock or -race reports exactly the pair of accesses this
// test provokes. Run with -race to see it fail.
func TestWatcherTickRacingARestartIsNotARace(t *testing.T) {
	directory := t.TempDir()
	init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(0, 44100)))))
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), init, 0o600); err != nil {
		t.Fatal(err)
	}
	current := &session{directory: directory}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			shiftNewSegments(current, 2)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 1; i <= 2000; i++ {
			current.resetTimeline(i)
			_ = current.startSegment()
		}
	}()
	wg.Wait()
}
