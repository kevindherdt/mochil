package transcode

import (
	"os"
	"path/filepath"
	"strings"
)

// ensureTimelineLocked works out the seek offset from the init segment. Caller holds timelineMu.
func ensureTimelineLocked(current *session, segmentSeconds int) bool {
	if current.start <= 0 || current.timelineKnown {
		return true
	}
	// The timescale lives in the init segment, which ffmpeg writes before the first media segment.
	init, err := os.ReadFile(filepath.Join(current.directory, "init.mp4"))
	if err != nil {
		return false
	}
	timescale := FragmentTimescale(init)
	if timescale == 0 {
		// The init file is present but carries no mdhd this parser understands (for example a non-fMP4
		// init). There is no shift to apply; serve the segment unshifted instead of retrying until the
		// ready timeout.
		current.timelineKnown = true
		return true
	}
	current.timelineOffset = uint64(current.start) * uint64(segmentSeconds) * uint64(timescale)
	current.timelineKnown = true
	return true
}

// shiftSegmentLocked moves one newly landed segment onto the track's timeline. Caller holds timelineMu.
// It reports whether the segment is on the timeline (already shifted, before the seek start, or just shifted).
func shiftSegmentLocked(current *session, name string, segmentSeconds int) bool {
	if current.start <= 0 || strings.HasSuffix(name, ".ts") {
		return true
	}
	index, ok := segmentIndex(name)
	if !ok || index < current.start {
		return true
	}
	if current.timelineShifted[name] {
		return true
	}
	if !ensureTimelineLocked(current, segmentSeconds) {
		return false
	}
	if current.timelineShifted == nil {
		current.timelineShifted = make(map[string]bool)
	}
	if current.timelineOffset == 0 {
		current.timelineShifted[name] = true
		return true
	}
	if err := shiftSegmentFile(filepath.Join(current.directory, name), current.timelineOffset); err != nil {
		return false // try again on the next poll
	}
	current.timelineShifted[name] = true
	return true
}

// shiftSegment brings one named segment onto the track's timeline on demand.
func shiftSegment(current *session, name string, segmentSeconds int) bool {
	current.timelineMu.Lock()
	defer current.timelineMu.Unlock()
	return shiftSegmentLocked(current, name, segmentSeconds)
}

// shiftNewSegments moves every segment this encode has produced onto the track's timeline. Only a seeked encode needs it:
// ffmpeg starts a `-ss` run's fMP4 clock at zero, so segment N is written as if it were segment 0.
func shiftNewSegments(current *session, segmentSeconds int) {
	current.timelineMu.Lock()
	defer current.timelineMu.Unlock()
	if current.start <= 0 || !ensureTimelineLocked(current, segmentSeconds) {
		return
	}
	entries, err := readDirectory(current.directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !SegmentName.MatchString(name) || current.timelineShifted[name] {
			continue
		}
		shiftSegmentLocked(current, name, segmentSeconds)
	}
}
