package web

import (
	"strings"

	"mochil/internal/video"
)

type resolvedVideoTracks struct {
	audioIndex    int
	hasAudio      bool
	subtitleIndex int
	hasSubtitle   bool
	preferenceKey string
}

func (m *multiServer) effectiveVideoPreferences(account, library string, item video.Item) video.LanguagePreferences {
	if m.videoPreferences != nil {
		effective, _ := m.videoPreferences.EffectiveForItem(account, library, item)
		return effective
	}
	return video.LanguagePreferences{
		AudioLanguage:    strings.ToLower(strings.TrimSpace(m.cfg.DefaultVideoPreferences.AudioLanguage)),
		SubtitleLanguage: strings.ToLower(strings.TrimSpace(m.cfg.DefaultVideoPreferences.SubtitleLanguage)),
	}
}

// resolveVideoTracks is the one place the server chooses an item's audio and
// subtitle tracks. Every video answer (detail, show episodes, Discover,
// Continue watching) carries these indexes so every client starts the same way.
func (m *multiServer) resolveVideoTracks(account, library string, item video.Item) resolvedVideoTracks {
	preferences := m.effectiveVideoPreferences(account, library, item)
	audioIndex, hasAudio, subtitleIndex, hasSubtitle := video.ResolveTracks(item.Audio, item.Subtitles, preferences)
	return resolvedVideoTracks{
		audioIndex:    audioIndex,
		hasAudio:      hasAudio,
		subtitleIndex: subtitleIndex,
		hasSubtitle:   hasSubtitle,
		preferenceKey: video.PreferenceSubject(item),
	}
}
