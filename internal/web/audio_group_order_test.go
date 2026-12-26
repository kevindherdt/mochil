package web

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"

	"mochil/internal/audio"
)

// referenceBuildAudioGroups is the uncached implementation the projection must
// keep producing byte-for-byte identical results to.
func referenceBuildAudioGroups(items []audio.Item, libraryID, groupType, query string) []androidAudioGroup {
	groups := make(map[string]*androidAudioGroup)
	matching := make(map[string]bool)
	for _, item := range items {
		name, subtitle := androidAudioGroupIdentity(item, groupType)
		if name == "" {
			continue
		}
		key := audioGroupItemID(libraryID, groupType, item)
		if query != "" && strings.Contains(strings.ToLower(name+" "+subtitle), query) {
			matching[key] = true
		}
		group := groups[key]
		if group == nil {
			group = &androidAudioGroup{ID: key, Name: name, Subtitle: subtitle, ArtworkItemID: item.ID, ArtworkLibraryID: libraryID}
			groups[key] = group
		} else if groupType == "albums" && !strings.EqualFold(group.Subtitle, subtitle) {
			group.Subtitle = "Various artists"
		}
		group.Count++
	}
	out := make([]androidAudioGroup, 0, len(groups))
	for key, group := range groups {
		if query != "" && !matching[key] && !strings.Contains(strings.ToLower(group.Name+" "+group.Subtitle), query) {
			continue
		}
		out = append(out, *group)
	}
	sortAudioGroups(out)
	return out
}

func projectionTestItems() []audio.Item {
	return []audio.Item{
		{ID: "a1", Album: "The Album", Artist: "Artist One", AlbumArtist: "Artist One", Path: "Albums/The Album/01.flac", Series: "Saga", SeriesIndex: 2},
		{ID: "a2", Album: "The Album", Artist: "Artist Two", AlbumArtist: "Artist Two", Path: "Albums/The Album/02.flac"},
		{ID: "a3", Album: "Album", Artist: "Artist One", AlbumArtist: "", Path: "Albums/Album/01.flac", Series: "Saga", SeriesIndex: 1},
		{ID: "a4", Album: "AN Album", Artist: "Artist Three", AlbumArtist: "Artist Three", Path: "Albums/AN Album/01.flac", Series: "Other", SeriesIndex: 1},
		{ID: "a5", Album: "Album", Artist: "Artist One", AlbumArtist: "Artist One", Path: "Archive/Album/01.flac"},
		{ID: "a6", Album: "Été", Artist: "Artiste", AlbumArtist: "Artiste", Path: "Albums/Été/01.flac"},
		{ID: "a7", Album: "été", Artist: "Artiste", AlbumArtist: "Artiste", Path: "Albums/été/01.flac"},
		{ID: "a8", Album: "", Artist: "Nameless", Path: "Albums/nameless/01.flac"},
		{ID: "a9", Album: "Album 10", Artist: "Artist One", AlbumArtist: "Artist One", Path: "Albums/Album 10/Disc 1/01.flac", Series: "Saga", SeriesIndex: 10},
		{ID: "a10", Album: "Album 2", Artist: "Artist One", AlbumArtist: "Artist One", Path: "Albums/Album 2/Disc_2/01.flac", Series: "Saga", SeriesIndex: 3},
	}
}

func TestAudioGroupProjectionMatchesReferenceAcrossOrderingsAndQueries(t *testing.T) {
	t.Parallel()
	items := projectionTestItems()
	queries := []string{"", "artist one", "artist two", "various artists", "album 2", "album 10", "saga", "été", "é", "the album", "missing"}
	for _, groupType := range []string{"albums", "artists", "series", "authors"} {
		for seed := int64(0); seed < 8; seed++ {
			shuffled := append([]audio.Item(nil), items...)
			rand.New(rand.NewSource(seed)).Shuffle(len(shuffled), func(i, j int) {
				shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
			})
			for _, query := range queries {
				got := buildAudioGroups(shuffled, "music", groupType, query)
				want := referenceBuildAudioGroups(shuffled, "music", groupType, query)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("groupType=%s seed=%d query=%q:\n got=%#v\nwant=%#v", groupType, seed, query, got, want)
				}
			}
		}
	}
}

func TestAudioGroupProjectionCacheInvalidatesAndReturnsCopies(t *testing.T) {
	t.Parallel()
	items := []audio.Item{
		{ID: "one", Album: "Album 1", Artist: "First", Path: "Shelf/Album1/01.flac"},
		{ID: "two", Album: "Album 1", Artist: "Second", Path: "Shelf/Album1/02.flac"},
		{ID: "three", Album: "Album 2", Artist: "First", Path: "Shelf/Album2/01.flac"},
	}
	first := buildAudioGroups(items, "music", "albums", "")
	if len(first) != 2 || first[0].Name != "Album 1" || first[0].Subtitle != "Various artists" || first[0].ArtworkItemID != "one" || first[0].Count != 2 {
		t.Fatalf("initial groups=%#v", first)
	}
	// Mutating a returned slice must not poison the cached projection.
	first[0].Name = "Tampered"
	first[0].Count = 99
	again := buildAudioGroups(items, "music", "albums", "")
	if again[0].Name != "Album 1" || again[0].Count != 2 {
		t.Fatalf("cached groups mutated through result: %#v", again)
	}
	albumOneID := again[0].ID

	// Renaming an album in place must rebuild and re-sort the projection.
	items[0].Album = "Renamed"
	renamed := buildAudioGroups(items, "music", "albums", "")
	if len(renamed) != 3 || renamed[0].Name != "Album 1" || renamed[1].Name != "Album 2" || renamed[2].Name != "Renamed" {
		t.Fatalf("renamed groups=%#v", renamed)
	}

	// Moving the remaining track to another folder gives it a new edition ID.
	items[1].Path = "Other/Album1/02.flac"
	moved := buildAudioGroups(items, "music", "albums", "")
	if moved[0].ID == albumOneID || moved[0].Name != "Album 1" || moved[0].ArtworkItemID != "two" {
		t.Fatalf("edition change not rebuilt: %#v", moved)
	}

	// Artist grouping follows AlbumArtist/Artist edits and appended tracks.
	artists := buildAudioGroups(items, "music", "artists", "")
	if len(artists) != 2 || artists[0].Name != "First" || artists[0].Count != 2 || artists[1].Name != "Second" {
		t.Fatalf("initial artists=%#v", artists)
	}
	items[0].AlbumArtist = "Third"
	items = append(items, audio.Item{ID: "four", Album: "Album 3", Artist: "Second", Path: "Shelf/Album3/01.flac"})
	artists = buildAudioGroups(items, "music", "artists", "")
	if len(artists) != 3 || artists[0].Name != "First" || artists[0].Count != 1 || artists[1].Name != "Second" || artists[1].Count != 2 || artists[2].Name != "Third" {
		t.Fatalf("updated artists=%#v", artists)
	}

	// Swapping same-album tracks changes the artwork track and must be seen.
	items = append(items, audio.Item{ID: "five", Album: "Album 3", Artist: "First", Path: "Shelf/Album3/02.flac"})
	beforeSwap := buildAudioGroups(items, "music", "albums", "")
	items[3], items[4] = items[4], items[3]
	afterSwap := buildAudioGroups(items, "music", "albums", "")
	var before, after androidAudioGroup
	for _, group := range beforeSwap {
		if group.Name == "Album 3" {
			before = group
		}
	}
	for _, group := range afterSwap {
		if group.Name == "Album 3" {
			after = group
		}
	}
	if before.ArtworkItemID != "four" || after.ArtworkItemID != "five" || before.Count != 2 || after.Count != 2 {
		t.Fatalf("reordered artwork not rebuilt: before=%#v after=%#v", before, after)
	}
}

func TestAudioGroupProjectionConcurrentFilteringIsSafe(t *testing.T) {
	t.Parallel()
	base := projectionTestItems()
	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			items := append([]audio.Item(nil), base...)
			items[0].Album = fmt.Sprintf("Album %d", worker%3)
			queries := []string{"", "album", "artist", "missing"}
			for round := 0; round < 30; round++ {
				groupType := []string{"albums", "artists"}[round%2]
				query := queries[(worker+round)%len(queries)]
				got := buildAudioGroups(items, "music", groupType, query)
				want := referenceBuildAudioGroups(items, "music", groupType, query)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("worker=%d round=%d groupType=%s query=%q mismatch", worker, round, groupType, query)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
}
