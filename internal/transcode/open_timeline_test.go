package transcode

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A seeked encode's segment can become visible before the watcher's next tick. Opening it must not hand the
// player a fragment whose timeline still starts at zero.
func TestOpenWaitForSeekedSegmentTimelineShift(t *testing.T) {
	root := t.TempDir()
	engine, err := NewEngine(root, "true", 1<<20, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	key := strings.Repeat("b", 32)
	directory := filepath.Join(root, key)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	const timescale = 44100
	init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(0, timescale)))))
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), init, 0o600); err != nil {
		t.Fatal(err)
	}
	current := &session{key: key, directory: directory, lastUsed: time.Now()}
	current.resetTimeline(5)
	engine.sessions[key] = current
	if err := os.WriteFile(filepath.Join(directory, "seg00005.m4s"), fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}

	file, _, err := engine.Open(key, "seg00005.m4s")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	want := uint64(5 * 2 * timescale)
	if got := tfdtValue(data); got != want {
		t.Fatalf("opened seeked segment tfdt = %d, want %d", got, want)
	}
}

// A seeked segment waits for an init file that has not landed yet, but an init file that is present without a
// readable mdhd cannot ever gain a timescale: serve the segment unshifted instead of timing out.
func TestOpenSeekedSegmentWithUnparseableInitServesUnshifted(t *testing.T) {
	root := t.TempDir()
	engine, err := NewEngine(root, "true", 1<<20, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	engine.readyAfter = 500 * time.Millisecond
	key := strings.Repeat("c", 32)
	directory := filepath.Join(root, key)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), []byte("not an mp4"), 0o600); err != nil {
		t.Fatal(err)
	}
	current := &session{key: key, directory: directory, lastUsed: time.Now()}
	current.resetTimeline(5)
	engine.sessions[key] = current
	if err := os.WriteFile(filepath.Join(directory, "seg00005.m4s"), fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	file, _, err := engine.Open(key, "seg00005.m4s")
	if err != nil {
		t.Fatalf("open with unparseable init: %v", err)
	}
	data, err := io.ReadAll(file)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 300*time.Millisecond {
		t.Fatalf("open waited %v for an unparseable init instead of serving unshifted", elapsed)
	}
	if got := tfdtValue(data); got != 0 {
		t.Fatalf("unparseable init changed segment tfdt to %d, want 0", got)
	}
}

func TestSeekedSegmentWaitsForMissingInit(t *testing.T) {
	directory := t.TempDir()
	current := &session{directory: directory, start: 5}
	segment := filepath.Join(directory, "seg00005.m4s")
	if err := os.WriteFile(segment, fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}
	if shiftSegment(current, "seg00005.m4s", 2) {
		t.Fatal("shifted a seeked segment before init.mp4 existed")
	}
	init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(0, 1000)))))
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), init, 0o600); err != nil {
		t.Fatal(err)
	}
	if !shiftSegment(current, "seg00005.m4s", 2) {
		t.Fatal("did not shift the segment once init.mp4 landed")
	}
	if got, want := tfdtValue(mustRead(t, segment)), uint64(5*2*1000); got != want {
		t.Fatalf("tfdt = %d, want %d", got, want)
	}
}
