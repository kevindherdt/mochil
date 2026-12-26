package video

import "testing"

func TestResolveTracksMatchesCodesNamesAndRegions(t *testing.T) {
	audio := []AudioStream{
		{Index: 1, Language: "eng", Title: "English 5.1", Default: true},
		{Index: 2, Language: "nl", Title: "Dutch"},
		{Index: 3, Language: "nld", Title: "Dutch (NL)"},
		{Index: 4, Language: "ja", Title: "Japanese"},
		{Index: 5, Language: "nb", Title: "Norwegian"},
	}
	cases := []struct {
		wanted string
		index  int
	}{
		{"en", 1},
		{"eng", 1},
		{"English", 1},
		{"en-US", 1},
		{"nl", 2},
		{"dut", 2},
		{"nld", 2},
		{"Dutch", 2},
		{"ja", 4},
		{"jpn", 4},
		{"Japanese", 4},
		{"ja-JP", 4},
		{"no", 5},
		{"nor", 5},
		{"Norwegian", 5},
		{"nb", 5},
		{"nob", 5},
		{"nb-NO", 5},
	}
	for _, test := range cases {
		index, ok := ResolveAudio(audio, test.wanted)
		if !ok || index != test.index {
			t.Fatalf("ResolveAudio(%q) = %d, %v; want %d", test.wanted, index, ok, test.index)
		}
	}
}

func TestResolveTracksMatchesTrackWithoutLanguageByTitle(t *testing.T) {
	audio := []AudioStream{
		{Index: 1, Language: "eng", Default: true},
		{Index: 2, Title: "Japanese"},
	}
	index, hasAudio, _, _ := ResolveTracks(audio, nil, LanguagePreferences{AudioLanguage: "ja"})
	if !hasAudio || index != 2 {
		t.Fatalf("title match audio = %d, %v; want 2", index, hasAudio)
	}
}

func TestResolveTracksSubtitleRankingPrefersFullTextThenHearingImpairedThenImageAndAvoidsSigns(t *testing.T) {
	subtitles := []SubtitleStream{
		{Index: 10, Language: "eng", Title: "Signs & Songs", Text: true, Default: true},
		{Index: 11, Language: "eng", Title: "English", Text: false},
		{Index: 12, Language: "eng", Title: "English SDH", Text: true},
		{Index: 13, Language: "eng", Title: "English", Text: true},
	}
	index, ok := ResolveSubtitle(subtitles, "en")
	if !ok || index != 13 {
		t.Fatalf("subtitle = %d, %v; want full text 13", index, ok)
	}
	withoutFull := []SubtitleStream{
		{Index: 10, Language: "eng", Title: "Signs & Songs", Text: true},
		{Index: 11, Language: "eng", Title: "English", Text: false},
		{Index: 12, Language: "eng", Title: "English SDH", Text: true},
	}
	index, ok = ResolveSubtitle(withoutFull, "en")
	if !ok || index != 12 {
		t.Fatalf("subtitle = %d, %v; want hearing impaired 12", index, ok)
	}
	signsOnly := []SubtitleStream{
		{Index: 10, Language: "eng", Title: "Signs & Songs", Text: true},
		{Index: 11, Language: "eng", Title: "English", Forced: true, Text: true},
	}
	index, ok = ResolveSubtitle(signsOnly, "en")
	if !ok || index != 10 {
		t.Fatalf("signs/forced fallback = %d, %v; want 10", index, ok)
	}
	forcedOnly := []SubtitleStream{
		{Index: 11, Language: "eng", Title: "English", Forced: true, Text: true},
	}
	index, ok = ResolveSubtitle(forcedOnly, "en")
	if !ok || index != 11 {
		t.Fatalf("forced only fallback = %d, %v; want 11", index, ok)
	}
}

func TestResolveTracksSkipsCommentaryAudioUnlessOnlyMatch(t *testing.T) {
	audio := []AudioStream{
		{Index: 1, Language: "eng", Title: "Director's Commentary", Default: true},
		{Index: 2, Language: "eng", Title: "English 5.1"},
	}
	index, ok := ResolveAudio(audio, "English")
	if !ok || index != 2 {
		t.Fatalf("audio = %d, %v; want non-commentary 2", index, ok)
	}
	commentaryOnly := []AudioStream{
		{Index: 1, Language: "eng", Title: "Director's Commentary", Default: true},
	}
	index, ok = ResolveAudio(commentaryOnly, "eng")
	if !ok || index != 1 {
		t.Fatalf("commentary fallback = %d, %v; want 1", index, ok)
	}
}

func TestResolveTracksMissingLanguageFallsBackSilently(t *testing.T) {
	audio := []AudioStream{
		{Index: 1, Language: "eng", Default: true},
		{Index: 2, Language: "jpn"},
	}
	subtitles := []SubtitleStream{{Index: 3, Language: "eng", Text: true}}
	audioIndex, hasAudio, subtitleIndex, hasSubtitle := ResolveTracks(audio, subtitles, LanguagePreferences{AudioLanguage: "Klingon", SubtitleLanguage: "Klingon"})
	if !hasAudio || audioIndex != 1 || hasSubtitle {
		t.Fatalf("missing language resolution = audio %d/%v subtitle %d/%v", audioIndex, hasAudio, subtitleIndex, hasSubtitle)
	}
	audioIndex, hasAudio, subtitleIndex, hasSubtitle = ResolveTracks(audio, subtitles, LanguagePreferences{AudioLanguage: "jpn", SubtitleLanguage: "eng"})
	if !hasAudio || audioIndex != 2 || !hasSubtitle || subtitleIndex != 3 {
		t.Fatalf("matched language resolution = audio %d/%v subtitle %d/%v", audioIndex, hasAudio, subtitleIndex, hasSubtitle)
	}
	_, hasAudio, _, hasSubtitle = ResolveTracks(audio, subtitles, LanguagePreferences{AudioLanguage: "eng", SubtitleLanguage: "off"})
	if !hasAudio || hasSubtitle {
		t.Fatalf("off subtitles = audio %v subtitle %v", hasAudio, hasSubtitle)
	}
}

func TestResolveTracksUsesEachItemsOwnTrackNumbers(t *testing.T) {
	firstEpisode := []AudioStream{{Index: 1, Language: "eng", Default: true}, {Index: 2, Language: "jpn"}}
	secondEpisode := []AudioStream{{Index: 3, Language: "eng", Default: true}, {Index: 4, Language: "jpn"}}
	episodeOneIndex, _ := ResolveAudio(firstEpisode, "ja")
	episodeTwoIndex, ok := ResolveAudio(secondEpisode, "ja")
	if episodeOneIndex != 2 || !ok || episodeTwoIndex != 4 {
		t.Fatalf("episode audio = %d and %d (%v); want 2 and 4", episodeOneIndex, episodeTwoIndex, ok)
	}
}

func TestPreferenceSubjectUsesShowOrFilm(t *testing.T) {
	if got := PreferenceSubject(Item{ID: "ep-1", Show: "Show A"}); got != "Show A" {
		t.Fatalf("episode subject = %q", got)
	}
	if got := PreferenceSubject(Item{ID: "movie-1", Title: "Overdrive"}); got != "film:movie-1" {
		t.Fatalf("film subject = %q", got)
	}
}
