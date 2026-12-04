package transcode

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// makeBox builds a complete MP4 box in memory.
func makeBox(kind string, body []byte) []byte {
	out := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(out, uint32(8+len(body)))
	copy(out[4:8], kind)
	return append(out, body...)
}

func tfdtBox(version uint8, value uint64) []byte {
	body := make([]byte, 4+12)
	body[0] = version
	if version == 1 {
		binary.BigEndian.PutUint64(body[4:], value)
	} else {
		binary.BigEndian.PutUint32(body[4:], uint32(value))
	}
	return makeBox("tfdt", body[:4+map[bool]int{true: 8, false: 4}[version == 1]])
}

func mdhdBody(version uint8, timescale uint32) []byte {
	body := make([]byte, 4+16+8)
	body[0] = version
	at := 4 + 8
	if version == 1 {
		at = 4 + 16
	}
	binary.BigEndian.PutUint32(body[at:], timescale)
	return body
}

func tfdtValue(segment []byte) uint64 {
	body := firstBody(firstBody(firstBody(segment, "moof"), "traf"), "tfdt")
	if len(body) < 8 {
		return 0
	}
	if body[0] == 1 && len(body) >= 12 {
		return binary.BigEndian.Uint64(body[4:12])
	}
	return uint64(binary.BigEndian.Uint32(body[4:8]))
}

func fragment(value uint64) []byte {
	trun := makeBox("trun", make([]byte, 12))
	traf := makeBox("traf", append(tfdtBox(1, value), trun...))
	return makeBox("moof", traf)
}

// A seeked encode writes its first segment with a zero clock; the fragment has to be moved onto the track's timeline or the
// player sees a segment that disagrees with the manifest.
func TestShiftFragmentTimelineAddsTheSeekOffset(t *testing.T) {
	// 44.1kHz, ten seconds in.
	offset := uint64(44100 * 10)
	shifted, changed := ShiftFragmentTimeline(fragment(0), offset)
	if !changed {
		t.Fatal("a zero-timestamp fragment was reported unchanged")
	}
	if got := tfdtValue(shifted); got != offset {
		t.Fatalf("tfdt = %d, want %d", got, offset)
	}
	// Shifting again would double it, which is why the watcher tracks what it already did.
	again, changed := ShiftFragmentTimeline(shifted, offset)
	if !changed || tfdtValue(again) != offset {
		// The function itself is unconditional; idempotence lives in the caller. This documents that boundary.
		if tfdtValue(again) != offset+offset {
			t.Fatalf("second shift = %d", tfdtValue(again))
		}
	}
}

func TestShiftIgnoresSegmentsWithoutATimeline(t *testing.T) {
	// An MPEG-TS segment is not boxes at all; it must pass through untouched.
	ts := []byte{0x47, 0x40, 0x11, 0x10, 0, 0, 0, 0, 0, 0, 0, 0}
	if _, changed := ShiftFragmentTimeline(append([]byte(nil), ts...), 44100*10); changed {
		t.Fatal("a transport-stream segment was treated as a fragment")
	}
}

func TestFragmentTimescale(t *testing.T) {
	for _, version := range []uint8{0, 1} {
		init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(version, 44100)))))
		if got := FragmentTimescale(init); got != 44100 {
			t.Fatalf("version %d: timescale = %d", version, got)
		}
	}
	if got := FragmentTimescale([]byte("not an mp4")); got != 0 {
		t.Fatalf("garbage init reported timescale %d", got)
	}
}

// The real thing: ffmpeg, the production arguments, and the assertion the audit made by hand.
func TestSeekedAudioEncodeIsShiftedOntoTheTimeline(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	directory := t.TempDir()
	source := filepath.Join(directory, "tone.wav")
	generate := exec.Command(ffmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=14", source)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg cannot synthesise a tone here: %v %s", err, output)
	}
	segments := filepath.Join(directory, "hls")
	if err := os.MkdirAll(segments, 0o700); err != nil {
		t.Fatal(err)
	}
	// The same shape internal/audio/hls.go asks for, seeking to segment 5 of a 2s-segment playlist.
	encode := exec.Command(ffmpeg, "-v", "error", "-nostdin", "-y",
		"-ss", "10", "-i", source, "-map", "0:a:0", "-vn", "-sn", "-c:a", "aac", "-ac", "2", "-b:a", "192k",
		"-f", "hls", "-hls_time", "2", "-hls_list_size", "0", "-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", "init.mp4", "-hls_segment_filename", filepath.Join(segments, "seg%05d.m4s"),
		"-start_number", "5", "-hls_flags", "independent_segments+temp_file", filepath.Join(segments, "_ffmpeg.m3u8"))
	if output, err := encode.CombinedOutput(); err != nil {
		t.Fatalf("encode: %v %s", err, output)
	}
	init, err := os.ReadFile(filepath.Join(segments, "init.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	timescale := FragmentTimescale(init)
	if timescale == 0 {
		t.Fatal("no timescale in the init segment")
	}
	segment, err := os.ReadFile(filepath.Join(segments, "seg00005.m4s"))
	if err != nil {
		t.Fatal(err)
	}
	if before := tfdtValue(segment); before != 0 {
		t.Fatalf("this encode already starts at %d; the test assumes ffmpeg's zero-start", before)
	}
	offset := uint64(5) * 2 * uint64(timescale) // segment 5 of a 2s playlist is 10 seconds in
	shifted, changed := ShiftFragmentTimeline(segment, offset)
	if !changed {
		t.Fatal("nothing shifted")
	}
	if got, want := tfdtValue(shifted), offset; got != want {
		t.Fatalf("tfdt after shift = %d, want %d (10s at %d Hz)", got, want, timescale)
	}
}

// End to end through the engine: a seeked encode must leave segments on disk whose timeline matches the playlist, not one
// that starts at zero.
func TestEngineShiftsEverySegmentOfASeekedEncode(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	root := t.TempDir()
	source := filepath.Join(root, "tone.wav")
	if output, err := exec.Command(ffmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=14", source).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg cannot synthesise a tone here: %v %s", err, output)
	}
	engine, err := NewEngine(filepath.Join(root, "hls"), ffmpeg, 1<<20, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	request := Request{
		Source:  Source{LibraryID: "music", ItemID: "tone", Revision: "one", Kind: "audio"},
		Variant: "aac-fmp4",
		Arguments: func(start int, directory string) []string {
			args := []string{"-v", "error", "-nostdin", "-y"}
			if start > 0 {
				args = append(args, "-ss", fmt.Sprint(start*2))
			}
			return append(args, "-i", "/proc/self/fd/3", "-map", "0:a:0", "-vn", "-sn", "-c:a", "aac", "-ac", "2", "-b:a", "192k",
				"-f", "hls", "-hls_time", "2", "-hls_list_size", "0", "-hls_segment_type", "fmp4",
				"-hls_fmp4_init_filename", "init.mp4", "-hls_segment_filename", filepath.Join(directory, "seg%05d.m4s"),
				"-start_number", fmt.Sprint(start), "-hls_flags", "independent_segments+temp_file", filepath.Join(directory, "_ffmpeg.m3u8"))
		},
	}
	sourceFile, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Ensure(sourceFile, request, 5); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	directory := filepath.Join(engine.root, engine.Key(request))
	// Ensure starts the encode and returns once the playlist is usable; the segment itself lands a moment later.
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if readyFile(filepath.Join(directory, "seg00005.m4s")) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	init, err := os.ReadFile(filepath.Join(directory, "init.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	timescale := FragmentTimescale(init)
	if timescale == 0 {
		t.Fatal("no timescale")
	}
	// The watcher shifts a segment on its next tick after the file lands, so reading the instant it is ready
	// races it; wait for the shift the way a player's next request would.
	want := uint64(5*2) * uint64(timescale)
	var segment []byte
	for shiftDeadline := time.Now().Add(10 * time.Second); time.Now().Before(shiftDeadline); time.Sleep(25 * time.Millisecond) {
		segment, err = os.ReadFile(filepath.Join(directory, "seg00005.m4s"))
		if err != nil {
			t.Fatal(err)
		}
		if tfdtValue(segment) == want {
			break
		}
	}
	if got := tfdtValue(segment); got != want {
		t.Fatalf("segment 5 carries tfdt %d, want %d (10s): the engine did not shift the seeked encode", got, want)
	}
}

// A second seek can land on a segment index the previous seek already wrote. That file belongs to the previous run's
// timeline: keeping it means the watcher shifts an already-shifted fragment, and Ensure hands it back as ready instead
// of re-encoding. resetTimeline therefore has to delete it, and only the ones at or after the new start -- everything
// before it is the track's own past and is still correct.
func TestResetTimelineDropsThePreviousSeeksSegments(t *testing.T) {
	directory := t.TempDir()
	write := func(name string, value uint64) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, name), fragment(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("seg00002.m4s", 4000)
	write("seg00010.m4s", 20000)
	write("seg00012.m4s", 24000)

	current := &session{directory: directory, start: 10}
	current.timelineKnown = true
	current.timelineOffset = 20000
	current.timelineShifted = map[string]bool{"seg00010.m4s": true}
	current.resetTimeline(3)

	if _, err := os.Stat(filepath.Join(directory, "seg00002.m4s")); err != nil {
		t.Fatalf("a segment before the new start was dropped: %v", err)
	}
	for _, name := range []string{"seg00010.m4s", "seg00012.m4s"} {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Fatalf("%s survived a seek that will rewrite it", name)
		}
	}
	if current.timelineKnown || current.timelineOffset != 0 || len(current.timelineShifted) != 0 {
		t.Fatalf("timeline state survived the reset: known=%v offset=%d shifted=%v",
			current.timelineKnown, current.timelineOffset, current.timelineShifted)
	}
}

// The same seek, end to end through the watcher: the fragment the new encode writes at a name the old one used must end
// up on the new offset exactly once, not on the old offset plus the new one.
func TestASeekBackOntoAnOldIndexIsShiftedOnce(t *testing.T) {
	directory := t.TempDir()
	init := makeBox("moov", makeBox("trak", makeBox("mdia", makeBox("mdhd", mdhdBody(1, 1000)))))
	if err := os.WriteFile(filepath.Join(directory, "init.mp4"), init, 0o600); err != nil {
		t.Fatal(err)
	}
	// What the previous seek to segment 10 left behind: already on segment 10's timeline.
	if err := os.WriteFile(filepath.Join(directory, "seg00005.m4s"), fragment(20000), 0o600); err != nil {
		t.Fatal(err)
	}
	current := &session{directory: directory, start: 3}
	current.resetTimeline(3)
	// ffmpeg restarts at segment 3 and rewrites segment 5 with a zero clock.
	if err := os.WriteFile(filepath.Join(directory, "seg00005.m4s"), fragment(0), 0o600); err != nil {
		t.Fatal(err)
	}
	shiftNewSegments(current, 2)
	segment, err := os.ReadFile(filepath.Join(directory, "seg00005.m4s"))
	if err != nil {
		t.Fatal(err)
	}
	// Segment 3 of a 2 s playlist is 6 s in at 1000 ticks/s.
	if got, want := tfdtValue(segment), uint64(3*2*1000); got != want {
		t.Fatalf("tfdt after the seek back = %d, want %d", got, want)
	}
	// And the watcher's next tick leaves it alone rather than shifting it again.
	shiftNewSegments(current, 2)
	segment, err = os.ReadFile(filepath.Join(directory, "seg00005.m4s"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tfdtValue(segment), uint64(3*2*1000); got != want {
		t.Fatalf("a second tick moved the segment again: tfdt = %d, want %d", got, want)
	}
}
