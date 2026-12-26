package jellyfinsource

import (
	"net/url"
	"path"
	"regexp"
	"strconv"
)

var hlsSegmentFilename = regexp.MustCompile(`(?i)^(?:seg)?([0-9]+)\.(?:ts|m4s)$`)

func hlsSegmentNumberFromResource(raw string) (int, bool) {
	name := raw
	if parsed, err := url.Parse(raw); err == nil && parsed.Path != "" {
		name = path.Base(parsed.Path)
	} else {
		name = path.Base(raw)
	}
	matches := hlsSegmentFilename.FindStringSubmatch(name)
	if len(matches) != 2 {
		return 0, false
	}
	value, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, false
	}
	return value, true
}

// HLSResourceSegmentNumber reports the media segment number for a resource route when its upstream filename carries
// one (seg00030.ts / seg1.m4s), so a failure warning can name it without logging the upstream address or query.
func (s *Service) HLSResourceSegmentNumber(playbackID, resourceID string) (int, bool) {
	s.playbackMu.Lock()
	defer s.playbackMu.Unlock()
	playback := s.playbacks[playbackID]
	if playback == nil {
		return 0, false
	}
	resource, ok := playback.resources[resourceID]
	if !ok {
		return 0, false
	}
	return hlsSegmentNumberFromResource(resource.URL)
}
