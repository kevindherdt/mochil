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

// The handlers hand over 0 for a missing, unparsable or out-of-range ?limit=, and 0 used to mean
// "return everything".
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
