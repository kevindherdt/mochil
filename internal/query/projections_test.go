package query

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mochil/internal/catalog"
)

type seriesKey struct{ libraryID, name string }

// referenceSeries is the pre-cache series implementation. Filtered requests now read the cached projection,
// and every case must still produce exactly these rows, counts, representatives and anchors.
func referenceSeries(service *Service, request SeriesRequest) SeriesPage {
	query := strings.ToLower(strings.TrimSpace(request.Query))
	bucket := strings.ToUpper(strings.TrimSpace(request.Bucket))
	counts := make(map[seriesKey]int)
	representatives := make(map[seriesKey]indexedBook)
	standaloneCounts := make(map[string]int)
	standaloneRepresentatives := make(map[string]indexedBook)
	libraryNames := make(map[string]string)
	for _, library := range service.libraries {
		if request.LibraryID != "" && request.LibraryID != library.library.ID {
			continue
		}
		libraryNames[library.library.ID] = library.library.Name
		for _, indexed := range library.snapshot() {
			book := indexed.book
			if book.Series == "" {
				if (query == "" || strings.Contains(indexed.searchKey, query)) && (bucket == "" || indexed.bucket == bucket) {
					standaloneCounts[library.library.ID]++
					if current, ok := standaloneRepresentatives[library.library.ID]; !ok || catalog.NaturalKeyLess(indexed.titleKey, current.titleKey) || (indexed.titleKey == current.titleKey && book.ID < current.book.ID) {
						standaloneRepresentatives[library.library.ID] = indexed
					}
				}
				continue
			}
			if query == "" || strings.Contains(indexed.searchKey, query) {
				key := seriesKey{library.library.ID, book.Series}
				counts[key]++
				if current, ok := representatives[key]; !ok || indexedSeriesLess(indexed, current) || (!indexedSeriesLess(current, indexed) && book.ID < current.book.ID) {
					representatives[key] = indexed
				}
			}
		}
	}
	out := make([]SeriesResult, 0, len(counts)+len(standaloneCounts))
	for key, count := range counts {
		seriesBucket := catalog.Bucket(key.name)
		if bucket == "" || bucket == seriesBucket {
			out = append(out, SeriesResult{LibraryID: key.libraryID, LibraryName: libraryNames[key.libraryID], Name: key.name, Bucket: seriesBucket, Count: count, Representative: representatives[key].book})
		}
	}
	for libraryID, count := range standaloneCounts {
		if count > 0 {
			out = append(out, SeriesResult{LibraryID: libraryID, LibraryName: libraryNames[libraryID], Name: StandaloneSeriesName, Count: count, Unsorted: true, Representative: standaloneRepresentatives[libraryID].book})
		}
	}
	sortSeriesResults(out)
	return paginateSeries(out, request)
}

func TestFilteredSeriesMatchesTheFullScanAcrossTiesAndBuckets(t *testing.T) {
	one, two := 1.0, 2.0
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	first := &testBackend{}
	first.replace([]catalog.Book{
		{ID: "alpha-1", Title: "Alpha One", Series: "The Wire", SeriesIndex: &two, Path: "Wire/Volume 2.epub", Authors: []string{"Ada"}, Modified: base},
		{ID: "alpha-2", Title: "Alpha Two", Series: "The Wire", SeriesIndex: &one, Path: "Wire/Volume 1.epub", Authors: []string{"Bea"}, Modified: base.Add(time.Hour)},
		{ID: "nested", Title: "Alpha Side", Series: "The Wire", SeriesIndex: &two, Path: "Wire/Side stories/story.epub", Authors: []string{"Cia"}},
		{ID: "wire", Title: "Wire Book", Series: "Wire", Authors: []string{"Ada"}},
		{ID: "a-wire", Title: "A Wire", Series: "A Wire", Authors: []string{"Bea"}},
		{ID: "subset-early", Title: "Aardvark", Series: "Subset Series", SeriesIndex: &one, Authors: []string{"Nobody"}},
		{ID: "subset-match", Title: "Zebra", Series: "Subset Series", SeriesIndex: &two, Authors: []string{"Alpha"}},
		{ID: "tie-1", Title: "Same Title", Series: "Tie Series", Path: "dir/one.epub", Authors: []string{"Ada"}},
		{ID: "tie-2", Title: "Same Title", Series: "Tie Series", Path: "dir/two.epub", Authors: []string{"Ada"}},
		{ID: "standalone-a", Title: "Alpha Loose", Authors: []string{"Ada"}},
		{ID: "standalone-z", Title: "Zulu Loose", Authors: []string{"Bea"}},
		{ID: "standalone-dupe", Title: "Alpha Loose", Authors: []string{"Cia"}},
		{ID: "named-standalone", Title: "Named Standalone", Series: StandaloneSeriesName, Authors: []string{"Ada"}},
	})
	second := &testBackend{}
	second.replace([]catalog.Book{
		{ID: "b-alpha", Title: "Alpha Elsewhere", Series: "The Wire", SeriesIndex: &two, Authors: []string{"Dee"}},
		{ID: "b-wire", Title: "Wire Elsewhere", Series: "Wire", Authors: []string{"Dee"}},
		{ID: "b-standalone", Title: "Beta Loose", Authors: []string{"Alpha"}},
	})
	empty := &testBackend{}
	service := New([]Library{
		{ID: "a", Name: "First", Store: first},
		{ID: "b", Name: "Second", Store: second},
		{ID: "c", Name: "Empty", Store: empty},
	})

	queries := []string{"", "alpha", "wire", "the", "ada", "missing", "  ALPHA  "}
	buckets := []string{"", "A", "W", "T", "Z", "#"}
	libraries := []string{"", "a", "b", "c", "missing"}
	anchors := []string{"", "alpha-1", "alpha-2", "nested", "subset-early", "subset-match", "tie-2", "standalone-a", "missing"}
	for _, query := range queries {
		for _, bucket := range buckets {
			if query == "" && bucket == "" {
				continue // the unfiltered series path has its own tests
			}
			for _, libraryID := range libraries {
				for _, afterID := range anchors {
					for _, offset := range []int{-1, 0, 1, 2, 100} {
						request := SeriesRequest{
							LibraryID: libraryID,
							Query:     query,
							Bucket:    bucket,
							Limit:     2,
							Offset:    offset,
							AfterID:   afterID,
						}
						if afterID != "" {
							request.AfterLibraryID = libraryID
						}
						want := referenceSeries(service, request)
						got := service.Series(request)
						if !sameSeriesPage(got, want) {
							t.Fatalf("request %+v:\n got %s\nwant %s", request, formatSeriesPage(got), formatSeriesPage(want))
						}
					}
				}
			}
		}
	}

	// Limit edge cases and the unpaged aggregate must page the same filtered rows too.
	for _, request := range []SeriesRequest{
		{Query: "alpha", Limit: 0},
		{Query: "alpha", Limit: -3},
		{Query: "alpha", Limit: MaxPageSize + 400},
		{Query: "alpha", Unpaged: true},
		{Query: "alpha", Limit: 2, Offset: 1},
		{Query: "alpha", Limit: 1, AfterLibraryID: "b", AfterID: "b-alpha"},
		{Query: "alpha", Limit: 1, AfterLibraryID: "a", AfterID: "missing"},
	} {
		want := referenceSeries(service, request)
		got := service.Series(request)
		if !sameSeriesPage(got, want) {
			t.Fatalf("request %+v:\n got %s\nwant %s", request, formatSeriesPage(got), formatSeriesPage(want))
		}
	}
}

func TestFilteredSeriesPageRefreshesAndDoesNotMutateCache(t *testing.T) {
	backend := &testBackend{}
	backend.replace([]catalog.Book{
		{ID: "one", Title: "One", Series: "Old Series", Authors: []string{"Alpha"}},
		{ID: "two", Title: "Two", Series: "Other Series", Authors: []string{"Beta"}},
	})
	service := New([]Library{{ID: "books", Name: "Books", Store: backend}})
	page := service.Series(SeriesRequest{LibraryID: "books", Query: "alpha"})
	if len(page.Items) != 1 || page.Items[0].Name != "Old Series" || page.Items[0].Count != 1 {
		t.Fatalf("initial filtered page = %+v", page)
	}
	page.Items[0].Name = "Mutated"
	page.Items[0].Count = 99
	again := service.Series(SeriesRequest{LibraryID: "books", Query: "alpha"})
	if len(again.Items) != 1 || again.Items[0].Name != "Old Series" || again.Items[0].Count != 1 {
		t.Fatalf("filtered page exposed cached projection: %+v", again)
	}

	backend.replace([]catalog.Book{
		{ID: "three", Title: "Three", Series: "New Series", Authors: []string{"Alpha"}, Path: "New/three.epub"},
		{ID: "four", Title: "Four", Series: "New Series", Authors: []string{"Gamma"}, Path: "New/four.epub"},
	})
	refreshed := service.Series(SeriesRequest{LibraryID: "books", Query: "alpha"})
	if len(refreshed.Items) != 1 || refreshed.Items[0].Name != "New Series" || refreshed.Items[0].Count != 1 || refreshed.Items[0].Representative.ID != "three" {
		t.Fatalf("filtered series did not refresh on version change: %+v", refreshed)
	}
}

func sameSeriesPage(got, want SeriesPage) bool {
	if got.Total != want.Total || got.AnchorFound != want.AnchorFound || got.HasMore != want.HasMore || len(got.Items) != len(want.Items) {
		return false
	}
	for index := range got.Items {
		left, right := got.Items[index], want.Items[index]
		if left.LibraryID != right.LibraryID || left.LibraryName != right.LibraryName || left.Name != right.Name ||
			left.Bucket != right.Bucket || left.Count != right.Count || left.Unsorted != right.Unsorted ||
			left.Representative.ID != right.Representative.ID || left.Representative.Path != right.Representative.Path {
			return false
		}
	}
	return true
}

func formatSeriesPage(page SeriesPage) string {
	rows := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		rows = append(rows, fmt.Sprintf("%s/%s count=%d rep=%s unsorted=%t bucket=%q", item.LibraryID, item.Name, item.Count, item.Representative.ID, item.Unsorted, item.Bucket))
	}
	return fmt.Sprintf("total=%d anchor=%t more=%t items=[%s]", page.Total, page.AnchorFound, page.HasMore, strings.Join(rows, ", "))
}
