package ingest

import (
	"strings"
	"testing"
)

// The filesystem limit is on the whole path component, and the extension is part of it. truncatePart only cut names
// that were already longer than 255 bytes, so a title of 251–255 bytes was left alone, ".epub" pushed the component to
// 256–260, and the target every in-function check called valid was refused by the filesystem (or by Plan's own
// confinement check) after the batch had already staged the files.
func TestANameIsTruncatedToLeaveRoomForItsExtension(t *testing.T) {
	for _, length := range []int{250, 251, 252, 255, 256, 400} {
		title := strings.Repeat("a", length)
		path, ok := TargetFor(NamingCalibre, "/incoming/book.epub", Proposal{Kind: Publication, Title: title, Authors: []string{"Author"}})
		if !ok {
			continue // a preset that refuses the row outright is allowed; producing an invalid path is not
		}
		component := path[strings.LastIndexByte(path, '/')+1:]
		if len(component) > maximumPathComponentBytes {
			t.Fatalf("a %d-byte title produced a %d-byte component: the extension was not accounted for", length, len(component))
		}
		if !ValidManagedPath(path) {
			t.Fatalf("a %d-byte title produced an invalid target %q", length, path)
		}
	}
}

// The same limit on the default preset's suggestion, which had no truncation at all: any title of 251 bytes or more
// was a target preview showed and Plan then refused, and one such row fails the whole batch.
func TestTheSuggestedTargetIsAlsoTruncated(t *testing.T) {
	for _, length := range []int{251, 255, 300, 4096} {
		target := suggestedTarget("/incoming/book.epub", Proposal{Kind: Publication, Title: strings.Repeat("b", length)})
		if target == "" {
			t.Fatalf("a %d-byte title produced no target at all", length)
		}
		component := target[strings.LastIndexByte(target, '/')+1:]
		if len(component) > maximumPathComponentBytes {
			t.Fatalf("a %d-byte title produced a %d-byte component", length, len(component))
		}
		if !ValidManagedPath(target) {
			t.Fatalf("a %d-byte title produced an invalid target %q", length, target)
		}
	}
}

// Suffixes added after truncation (a year, a track prefix, an episode label plus the series
// name) used to push the final filename component over NAME_MAX, so discovery offered a target
// that ValidManagedPath and Plan then refused and the whole batch failed.
func TestSuggestedTargetTruncatesTheFinalComponentWithItsSuffixes(t *testing.T) {
	cases := map[string]struct {
		source   string
		proposal Proposal
	}{
		"movie with year": {
			source:   "x.mkv",
			proposal: Proposal{Kind: Video, Title: strings.Repeat("m", 247), Year: 2024},
		},
		"episode with long series and title": {
			source:   "x.mkv",
			proposal: Proposal{Kind: Video, Series: strings.Repeat("s", 300), Season: 1, Episode: 1, Title: strings.Repeat("t", 300)},
		},
		"music track with number": {
			source:   "x.flac",
			proposal: Proposal{Kind: Music, AlbumArtist: "Artist", Album: "Album", Title: strings.Repeat("u", 247), Track: 1},
		},
		"book volume with long series and title": {
			source:   "x.epub",
			proposal: Proposal{Kind: Publication, Authors: []string{"Author"}, Series: strings.Repeat("r", 300), SeriesIndex: ptrFloat(3), Title: strings.Repeat("w", 300)},
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			target := suggestedTarget(test.source, test.proposal)
			if target == "" {
				t.Fatal("no target suggested")
			}
			for _, component := range strings.Split(target, "/") {
				if len(component) > maximumPathComponentBytes {
					t.Fatalf("component %q is %d bytes, want at most %d", component, len(component), maximumPathComponentBytes)
				}
			}
			if !ValidManagedPath(target) {
				t.Fatalf("suggested target %q is not a valid managed path", target)
			}
		})
	}
}

func ptrFloat(value float64) *float64 { return &value }
