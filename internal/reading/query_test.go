package reading

import (
	"fmt"
	"reflect"
	"testing"
)

func TestListLimitReturnsOnlyNewestPositionsDeterministically(t *testing.T) {
	store, _ := Open("")
	store.data.Accounts["reader"] = map[string]Position{
		readingKey("books", "old"):   {LibraryID: "books", BookID: "old", UpdatedAt: 1},
		readingKey("books", "beta"):  {LibraryID: "books", BookID: "beta", UpdatedAt: 3},
		readingKey("books", "alpha"): {LibraryID: "books", BookID: "alpha", UpdatedAt: 3},
		readingKey("books", "done"):  {LibraryID: "books", BookID: "done", UpdatedAt: 9, Finished: true},
	}
	positions := store.ListLimit("reader", false, 2)
	if len(positions) != 2 || positions[0].BookID != "alpha" || positions[1].BookID != "beta" {
		t.Fatalf("limited positions = %+v", positions)
	}
	positions[0].BookID = "mutated"
	if stored, _ := store.Get("reader", "books", "alpha"); stored.BookID != "alpha" {
		t.Fatal("limited list exposed mutable store state")
	}
}

func TestListLibraryLimitFiltersBeforeApplyingLimit(t *testing.T) {
	store, _ := Open("")
	store.data.Accounts["reader"] = map[string]Position{
		readingKey("other", "newest"): {LibraryID: "other", BookID: "newest", UpdatedAt: 9},
		readingKey("books", "new"):    {LibraryID: "books", BookID: "new", UpdatedAt: 7},
		readingKey("books", "old"):    {LibraryID: "books", BookID: "old", UpdatedAt: 3},
	}
	positions := store.ListLibraryLimit("reader", false, "books", 2)
	if len(positions) != 2 || positions[0].BookID != "new" || positions[1].BookID != "old" {
		t.Fatalf("library positions = %+v", positions)
	}
}

func TestListLimitBoundedTopKMatchesFullSort(t *testing.T) {
	store, _ := Open("")
	positions := make(map[string]Position)
	for index := range 40 {
		libraryID := "books"
		if index%3 == 0 {
			libraryID = "audio"
		}
		id := fmt.Sprintf("book-%02d", index)
		position := Position{
			LibraryID: libraryID,
			BookID:    id,
			UpdatedAt: int64(index / 4), // heavy ties across libraries and ids
			Fraction:  0.5,
		}
		if index%2 == 0 {
			position.Finished = true
		}
		if index%5 == 0 {
			position.Dismissed = true
		}
		positions[readingKey(libraryID, id)] = position
	}
	store.data.Accounts["reader"] = positions

	for _, libraryID := range []string{"", "books", "audio"} {
		for _, limit := range []int{1, 2, 7, 16, 50, 1000} {
			all := store.ListLibraryLimit("reader", false, libraryID, 0)
			want := all
			if len(want) > limit {
				want = want[:limit]
			}
			got := store.ListLibraryLimit("reader", false, libraryID, limit)
			if len(got) != len(want) {
				t.Fatalf("library=%q limit=%d len=%d want %d", libraryID, limit, len(got), len(want))
			}
			for index := range want {
				if !reflect.DeepEqual(got[index], want[index]) {
					t.Fatalf("library=%q limit=%d index=%d got=%+v want=%+v", libraryID, limit, index, got[index], want[index])
				}
			}
		}
	}
}

func TestListContinueLimitMatchesBoundedTopKOrderingAndFilters(t *testing.T) {
	store, _ := Open("")
	positions := make(map[string]Position)
	for index := range 30 {
		id := fmt.Sprintf("book-%02d", index)
		position := Position{
			LibraryID: "books",
			BookID:    id,
			UpdatedAt: int64(index / 3), // ties around the limit cutoff
			Fraction:  0.5,
		}
		switch {
		case index%7 == 0:
			position.Fraction = 0 // not started
		case index%7 == 1:
			position.Finished = true
		case index%7 == 2:
			position.Dismissed = true
		case index%7 == 3:
			position.Status = StatusOnHold
		case index%7 == 4:
			position.Status = StatusDropped
		}
		positions[readingKey("books", id)] = position
	}
	store.data.Accounts["reader"] = positions

	all := store.ListContinue("reader", "books", 0)
	if len(all) == 0 {
		t.Fatal("fixture has no continue candidates")
	}
	for _, limit := range []int{1, 2, 5, len(all), len(all) + 10} {
		want := all
		if len(want) > limit {
			want = want[:limit]
		}
		got := store.ListContinue("reader", "books", limit)
		if len(got) != len(want) {
			t.Fatalf("limit=%d len=%d want %d", limit, len(got), len(want))
		}
		for index := range want {
			if !reflect.DeepEqual(got[index], want[index]) {
				t.Fatalf("limit=%d index=%d got=%+v want=%+v", limit, index, got[index], want[index])
			}
		}
	}
}

func BenchmarkListLimitLargeAccount(b *testing.B) {
	store, _ := Open("")
	positions := make(map[string]Position, 100_000)
	for index := range 100_000 {
		id := fmt.Sprintf("book-%06d", index)
		positions[readingKey("books", id)] = Position{LibraryID: "books", BookID: id, UpdatedAt: int64(index)}
	}
	store.data.Accounts["reader"] = positions
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if got := store.ListLimit("reader", false, 100); len(got) != 100 {
			b.Fatal(len(got))
		}
	}
}
