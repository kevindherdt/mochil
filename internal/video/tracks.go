package video

import (
	"strings"
	"unicode"
)

// PreferenceSubject names the show or film a track choice belongs to. Shows
// are keyed by their show identity so every episode shares the choice; a film
// has no show, so its own item id is used.
func PreferenceSubject(item Item) string {
	if show := strings.TrimSpace(item.Show); show != "" {
		return show
	}
	if id := strings.TrimSpace(item.ID); id != "" {
		return "film:" + id
	}
	return strings.TrimSpace(item.Title)
}

var languageGroups = [][]string{
	{"en", "eng", "english"},
	{"nl", "dut", "nld", "dutch", "nederlands"},
	{"ja", "jpn", "japanese"},
	{"fr", "fre", "fra", "french", "francais", "français"},
	{"de", "ger", "deu", "german", "deutsch"},
	{"es", "spa", "spanish", "espanol", "español"},
	{"it", "ita", "italian", "italiano"},
	{"pt", "por", "portuguese", "portugues", "português", "brazilian portuguese"},
	{"ru", "rus", "russian"},
	{"ko", "kor", "korean"},
	{"zh", "chi", "zho", "chinese", "mandarin", "cantonese"},
	{"ar", "ara", "arabic"},
	{"pl", "pol", "polish"},
	{"sv", "swe", "swedish"},
	{"no", "nor", "norwegian", "nb", "nob", "nn", "nno", "bokmal", "bokmål", "nynorsk", "norwegian bokmal", "norwegian bokmål", "norwegian nynorsk"},
	{"da", "dan", "danish"},
	{"fi", "fin", "finnish"},
	{"tr", "tur", "turkish"},
	{"cs", "cze", "ces", "czech"},
	{"el", "gre", "ell", "greek"},
	{"he", "heb", "hebrew", "iw"},
	{"hi", "hin", "hindi"},
	{"th", "tha", "thai"},
	{"vi", "vie", "vietnamese"},
	{"uk", "ukr", "ukrainian"},
	{"id", "ind", "indonesian"},
	{"ro", "rum", "ron", "romanian"},
	{"hu", "hun", "hungarian"},
	{"bg", "bul", "bulgarian"},
	{"hr", "hrv", "croatian"},
	{"sr", "srp", "serbian"},
	{"sk", "slo", "slk", "slovak"},
	{"sl", "slv", "slovenian", "slovene"},
	{"lt", "lit", "lithuanian"},
	{"lv", "lav", "latvian"},
	{"et", "est", "estonian"},
	{"ca", "cat", "catalan"},
	{"eu", "baq", "eus", "basque"},
	{"gl", "glg", "galician"},
	{"is", "ice", "isl", "icelandic"},
	{"ms", "may", "msa", "malay"},
	{"tl", "tgl", "tagalog"},
	{"bn", "ben", "bengali"},
	{"ta", "tam", "tamil"},
	{"te", "tel", "telugu"},
	{"mr", "mar", "marathi"},
	{"ur", "urd", "urdu"},
	{"fa", "per", "fas", "persian", "farsi"},
	{"af", "afr", "afrikaans"},
	{"sw", "swa", "swahili"},
	{"sq", "alb", "sqi", "albanian"},
	{"hy", "arm", "hye", "armenian"},
	{"az", "aze", "azerbaijani"},
	{"be", "bel", "belarusian"},
	{"bs", "bos", "bosnian"},
	{"ka", "geo", "kat", "georgian"},
	{"kk", "kaz", "kazakh"},
	{"km", "khm", "khmer"},
	{"lo", "lao", "lao"},
	{"mk", "mac", "mkd", "macedonian"},
	{"ml", "mal", "malayalam"},
	{"mn", "mon", "mongolian"},
	{"ne", "nep", "nepali"},
	{"pa", "pan", "punjabi"},
	{"si", "sin", "sinhala"},
	{"so", "som", "somali"},
}

var languageAliases = func() map[string]string {
	aliases := make(map[string]string, len(languageGroups)*3)
	for _, group := range languageGroups {
		code := group[0]
		for _, alias := range group {
			aliases[alias] = code
		}
	}
	return aliases
}()

// canonicalLanguage collapses two- and three-letter codes in either ISO form,
// English names and region suffixes onto one lower-case language code.
func canonicalLanguage(value string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
	if normalized == "" {
		return ""
	}
	if code, ok := languageAliases[normalized]; ok {
		return code
	}
	token := normalized
	if index := strings.IndexAny(token, "-_([,/\t "); index > 0 {
		token = token[:index]
	}
	token = strings.Trim(token, ".:;!?")
	switch token {
	case "", "und", "unknown", "zxx", "mul", "mis":
		return ""
	}
	if code, ok := languageAliases[token]; ok {
		return code
	}
	return token
}

func sameTitle(left, right string) bool {
	return strings.EqualFold(
		strings.Join(strings.Fields(strings.TrimSpace(left)), " "),
		strings.Join(strings.Fields(strings.TrimSpace(right)), " "),
	)
}

func trackMatchesLanguage(language, title, wanted string) bool {
	wantedCode := canonicalLanguage(wanted)
	if wantedCode == "" {
		return false
	}
	if languageCode := canonicalLanguage(language); languageCode != "" {
		return languageCode == wantedCode
	}
	if sameTitle(title, wanted) {
		return true
	}
	titleCode := canonicalLanguage(title)
	return titleCode != "" && titleCode == wantedCode
}

func isOff(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), "off")
}

func titleTokens(title string) []string {
	lower := strings.ToLower(title)
	return strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func titleHasToken(title, wanted string) bool {
	for _, token := range titleTokens(title) {
		if token == wanted {
			return true
		}
	}
	return false
}

// isCommentary reports a commentary track by its title, which is how ffprobe
// and Jellyfin mark the disposition-less commentary streams.
func isCommentary(title string) bool {
	return titleHasToken(title, "commentary")
}

// isSignsOrSongs reports a subtitle intended only for signs or song lyrics.
func isSignsOrSongs(title string) bool {
	for _, token := range titleTokens(title) {
		switch token {
		case "signs", "sign", "songs", "song", "lyrics", "karaoke":
			return true
		}
	}
	return false
}

// isHearingImpaired reports an SDH/hearing-impaired subtitle by title.
func isHearingImpaired(title string) bool {
	normalized := strings.Join(titleTokens(title), " ")
	for _, marker := range []string{"sdh", "hearing impaired", "hard of hearing", "deaf"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

// DefaultAudioIndex picks the file's own default audio stream, falling back to
// the first stream when no stream is marked default.
func DefaultAudioIndex(streams []AudioStream) (int, bool) {
	if len(streams) == 0 {
		return 0, false
	}
	for _, stream := range streams {
		if stream.Default {
			return stream.Index, true
		}
	}
	return streams[0].Index, true
}

// ResolveAudio returns the matching audio stream, skipping commentary tracks
// unless nothing else matches. It never invents an index from another item or
// version: only this stream list's own indexes are considered.
func ResolveAudio(streams []AudioStream, wanted string) (int, bool) {
	if strings.TrimSpace(wanted) == "" || isOff(wanted) {
		return 0, false
	}
	bestIndex, bestRank := 0, 0
	found := false
	for _, stream := range streams {
		if !trackMatchesLanguage(stream.Language, stream.Title, wanted) {
			continue
		}
		rank := 0
		if isCommentary(stream.Title) {
			rank += 100
		}
		if !stream.Default {
			rank += 10
		}
		if !found || rank < bestRank {
			bestIndex, bestRank, found = stream.Index, rank, true
		}
	}
	return bestIndex, found
}

// ResolveSubtitle returns the matching subtitle track. Full text tracks beat
// hearing-impaired ones, which beat image tracks; forced and signs/songs
// tracks are used only when nothing else matches.
func ResolveSubtitle(streams []SubtitleStream, wanted string) (int, bool) {
	if strings.TrimSpace(wanted) == "" || isOff(wanted) {
		return 0, false
	}
	bestIndex, bestScore := 0, 0
	found := false
	for _, stream := range streams {
		if !trackMatchesLanguage(stream.Language, stream.Title, wanted) {
			continue
		}
		kind := 0
		if !stream.Text {
			kind = 2
		} else if isHearingImpaired(stream.Title) {
			kind = 1
		}
		score := kind * 10
		if stream.Forced || isSignsOrSongs(stream.Title) {
			// A forced or signs/songs track is used only when nothing else matches.
			score += 1000
		}
		if !stream.Default {
			score += 1
		}
		if !found || score < bestScore {
			bestIndex, bestScore, found = stream.Index, score, true
		}
	}
	return bestIndex, found
}

// ResolveTracks applies the stored language preferences to one item's streams:
// a matching audio track or the file default, and a matching subtitle or off.
func ResolveTracks(audio []AudioStream, subtitles []SubtitleStream, prefs LanguagePreferences) (audioIndex int, hasAudio bool, subtitleIndex int, hasSubtitle bool) {
	if index, ok := ResolveAudio(audio, prefs.AudioLanguage); ok {
		audioIndex, hasAudio = index, true
	} else {
		audioIndex, hasAudio = DefaultAudioIndex(audio)
	}
	if index, ok := ResolveSubtitle(subtitles, prefs.SubtitleLanguage); ok {
		subtitleIndex, hasSubtitle = index, true
	}
	return audioIndex, hasAudio, subtitleIndex, hasSubtitle
}
