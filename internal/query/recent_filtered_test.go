package query

import (
	"fmt"
	"testing"
	"time"

	"mochil/internal/catalog"
)

// A reading-status filter on the recent order must page the same rows the general scan produced, in the same order, with
// the same total -- the difference is that it no longer copies and sorts every match to do it.
func TestFilteredRecentPageMatchesTheGeneralScan(t *testing.T) {
	backend := &testBackend{}
	books := make([]catalog.Book, 500)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for index := range books {
		books[index] = catalog.Book{ID: fmt.Sprintf("b%03d", index), Title: fmt.Sprintf("Book %d", index), Modified: base.Add(time.Duration(index) * time.Minute)}
	}
	backend.replace(books)
	service := New([]Library{{ID: "books", Name: "Books", Store: backend}})
	// Keep every third book, the way a status filter keeps some of a shelf.
	keep := func(_ string, book catalog.Book) bool {
		var number int
		fmt.Sscanf(book.ID, "b%d", &number)
		return number%3 == 0
	}
	for _, offset := range []int{0, 30, 120} {
		filtered := service.Books(BooksRequest{LibraryID: "books", Sort: "recent", Limit: 25, Offset: offset, Keep: keep})
		// The same walk the general scan does, for comparison.
		var want []string
		for index := len(books) - 1; index >= 0; index-- { // newest first
			if keep("books", books[index]) {
				want = append(want, books[index].ID)
			}
		}
		if filtered.Total != len(want) {
			t.Fatalf("offset %d: total = %d, want %d", offset, filtered.Total, len(want))
		}
		end := min(offset+25, len(want))
		if len(filtered.Items) != end-offset {
			t.Fatalf("offset %d: %d items, want %d", offset, len(filtered.Items), end-offset)
		}
		for index, item := range filtered.Items {
			if item.Book.ID != want[offset+index] {
				t.Fatalf("offset %d item %d = %q, want %q", offset, index, item.Book.ID, want[offset+index])
			}
		}
	}
}

func BenchmarkFilteredRecentPage50000(b *testing.B) {
	backend := &testBackend{}
	books := make([]catalog.Book, 50_000)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for index := range books {
		books[index] = catalog.Book{ID: fmt.Sprintf("%06d", index), Title: fmt.Sprintf("Book %06d", index), Modified: base.Add(time.Duration(index) * time.Minute)}
	}
	backend.replace(books)
	service := New([]Library{{ID: "books", Name: "Books", Store: backend}})
	keep := func(_ string, book catalog.Book) bool { return len(book.ID)%5 != 0 }
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if got := service.Books(BooksRequest{LibraryID: "books", Sort: "recent", Limit: 120, Keep: keep}); len(got.Items) != 120 {
			b.Fatalf("%d items", len(got.Items))
		}
	}
}
