package musicnames

import (
	"strings"
	"testing"
)

func album() []Track {
	return []Track{
		{ID: "1", Path: "dl/Radiohead - OK Computer - 01 Airbag.MP3", Title: "Airbag", Artist: "Radiohead", Album: "OK Computer", Track: 1},
		{ID: "2", Path: "dl/02.mp3", Title: "Paranoid Android", Artist: "Radiohead", AlbumArtist: "Radiohead", Album: "OK Computer", Track: 2},
	}
}

func TestProposesArtistAlbumTrackTitleAndKeepsTheFileType(t *testing.T) {
	got := Propose(album(), nil)
	if got[0].To != "Radiohead/OK Computer/01 - Airbag.mp3" || got[1].To != "Radiohead/OK Computer/02 - Paranoid Android.mp3" || got[0].Status != "change" {
		t.Fatalf("%+v", got)
	}
}

func TestAlreadyNamedTracksAreLeftAlone(t *testing.T) {
	tracks := album()[:1]
	tracks[0].Path = "Radiohead/OK Computer/01 - Airbag.mp3"
	if got := Propose(tracks, nil); got[0].Status != "same" || got[0].To != "" {
		t.Fatalf("%+v", got)
	}
}

func TestUnsafeCharactersNeverReachThePathOrEscapeTheLibrary(t *testing.T) {
	tracks := []Track{{ID: "1", Path: "x.flac", Title: "../../etc/passwd: \"AC/DC\"?", Artist: "AC/DC", Album: "..", Track: 1}}
	got := Propose(tracks, nil)
	if got[0].Status != "problem" && (strings.Contains(got[0].To, "..") || strings.Count(got[0].To, "/") != 2) {
		t.Fatalf("%+v", got)
	}
	if clean := Clean(`  ..a/b\c:d*e?f"g<h>i|j.  `); clean != "a b c d e f g h i j" {
		t.Fatalf("%q", clean)
	}
	if Clean("..") != "" || Clean("\x00\x01") != "" {
		t.Fatal("nothing left means empty")
	}
}

func TestMissingTagsAreProblemsNotGuesses(t *testing.T) {
	for _, change := range []func(*Track){
		func(t *Track) { t.Artist, t.AlbumArtist = "", "" },
		func(t *Track) { t.Album = "" },
		func(t *Track) { t.Title = "" },
		func(t *Track) { t.Track = 0 },
		func(t *Track) { t.Path = "noextension" },
	} {
		track := album()[0]
		change(&track)
		if got := Propose([]Track{track}, nil); got[0].Status != "problem" || got[0].To != "" || got[0].Problem == "" {
			t.Fatalf("%+v", got)
		}
	}
}

func TestCollisionsAreCaughtInsideTheAlbumAndWithOtherFilesIgnoringCase(t *testing.T) {
	tracks := album()
	tracks[1].Title, tracks[1].Track = "AIRBAG", 1
	got := Propose(tracks, nil)
	if got[0].Status != "problem" || got[1].Status != "problem" {
		t.Fatalf("two tracks, one name: %+v", got)
	}
	other := func(rel string) bool { return rel == "Radiohead/OK Computer/01 - Airbag.mp3" }
	if got := Propose(album()[:1], other); got[0].Status != "problem" {
		t.Fatalf("an existing different file must block: %+v", got)
	}
	// a track already sitting at its own target is not a collision with itself
	own := album()[:1]
	own[0].Path = "radiohead/ok computer/01 - airbag.mp3"
	if got := Propose(own, other); got[0].Status == "problem" {
		t.Fatalf("%+v", got)
	}
}

func TestMultiDiscAlbumsKeepTheirDiscNumber(t *testing.T) {
	tracks := []Track{
		{ID: "1", Path: "a.mp3", Title: "One", Artist: "A", Album: "B", Track: 1, Disc: 1},
		{ID: "2", Path: "b.mp3", Title: "One again", Artist: "A", Album: "B", Track: 1, Disc: 2},
	}
	got := Propose(tracks, nil)
	if got[0].To != "A/B/1-01 - One.mp3" || got[1].To != "A/B/2-01 - One again.mp3" {
		t.Fatalf("%+v", got)
	}
}

func TestVeryLongNamesAreCutOrRefused(t *testing.T) {
	long := strings.Repeat("é", 300)
	got := Propose([]Track{{ID: "1", Path: "a.mp3", Title: long, Artist: long, Album: long, Track: 1}}, nil)
	if got[0].Status != "problem" {
		t.Fatalf("%+v", got[0])
	}
	if len([]rune(Clean(long))) != maximumComponent {
		t.Fatal("one component is bounded")
	}
}
