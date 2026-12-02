package query

import (
	"fmt"
	"testing"
)

// "The Wire" and "Wire" share a sort key, and the series list is built from a map, so with no final
// tiebreak the same request could return either order. Paging by offset then skipped or repeated rows.
func TestSeriesWithTheSameSortKeyHaveOneOrder(t *testing.T) {
	want := ""
	for attempt := 0; attempt < 50; attempt++ {
		items := []SeriesResult{{Name: "The Wire"}, {Name: "Wire"}, {Name: "A Wire"}}
		if attempt%2 == 1 {
			items[0], items[2] = items[2], items[0]
		}
		sortSeriesResults(items)
		got := fmt.Sprint(items[0].Name, "|", items[1].Name, "|", items[2].Name)
		if want == "" {
			want = got
		} else if got != want {
			t.Fatalf("order depends on input order: %q vs %q", got, want)
		}
	}
}

func TestAuthorsWithTheSameSortKeyHaveOneOrder(t *testing.T) {
	a := []AuthorResult{{Name: "The Same"}, {Name: "Same"}}
	b := []AuthorResult{{Name: "Same"}, {Name: "The Same"}}
	sortAuthorResults(a)
	sortAuthorResults(b)
	if a[0].Name != b[0].Name {
		t.Fatalf("order depends on input order: %q vs %q", a[0].Name, b[0].Name)
	}
}

// The handlers hand over 0 for a missing, unparsable or out-of-range ?limit=.
func TestAZeroLimitIsTheDefaultPageOnEveryPathNotOnlyTheAggregate(t *testing.T) {
	// The aggregate callers page, but a request that names one library goes through libraryIndex.seriesPage and
	// authorPage instead, and those two still read 0 as "everything" -- ?library=books answered with the whole list
	// while the same request without a library answered with a page. All four now resolve the limit here.
	items := make([]SeriesResult, DefaultPageSize+50)
	authors := make([]AuthorResult, DefaultPageSize+50)
	for i := range items {
		items[i].Name = fmt.Sprintf("series %04d", i)
		authors[i].Name = fmt.Sprintf("author %04d", i)
	}

	for _, request := range []SeriesRequest{{Limit: 0}, {Limit: -1}, {Limit: MaxPageSize + 400}, {}} {
		if page := paginateSeries(items, request); len(page.Items) != min(pageLimit(request.Limit, len(items), false), len(items)) {
			t.Fatalf("paginateSeries%s returned %d rows", fmt.Sprint(request), len(page.Items))
		}
		if page := paginateAuthors(authors, request); len(page.Items) != min(pageLimit(request.Limit, len(authors), false), len(authors)) {
			t.Fatalf("paginateAuthors%s returned %d rows", fmt.Sprint(request), len(page.Items))
		}
	}
	if got := len(paginateSeries(items, SeriesRequest{Limit: 0}).Items); got != DefaultPageSize {
		t.Fatalf("limit 0 returned %d rows, want the default page of %d", got, DefaultPageSize)
	}
	if got := len(paginateAuthors(authors, SeriesRequest{Limit: -1}).Items); got != DefaultPageSize {
		t.Fatalf("a negative limit returned %d authors, want the default page of %d", got, DefaultPageSize)
	}

	// The one caller that wants everything says so, and gets it -- which is what the KOReader group list needs.
	if got := len(paginateSeries(items, SeriesRequest{Unpaged: true}).Items); got != len(items) {
		t.Fatalf("an unpaged request returned %d series, want %d", got, len(items))
	}
	if got := len(paginateAuthors(authors, SeriesRequest{Unpaged: true}).Items); got != len(authors) {
		t.Fatalf("an unpaged request returned %d authors, want %d", got, len(authors))
	}
}

func TestAZeroLimitIsTheDefaultPageNotEverything(t *testing.T) {
	items := make([]SeriesResult, DefaultPageSize+50)
	for i := range items {
		items[i].Name = fmt.Sprintf("series %04d", i)
	}
	page := paginateSeries(items, SeriesRequest{Limit: 0})
	if len(page.Items) != DefaultPageSize {
		t.Fatalf("limit 0 returned %d items, want %d", len(page.Items), DefaultPageSize)
	}
	if !page.HasMore {
		t.Fatal("HasMore must be true when rows remain")
	}
}
