package catalog

import "testing"

func TestCatalogueSnapshotsDoNotExposeNestedBookStorage(t *testing.T) {
	index := 2.0
	original := Book{ID: "one", Authors: []string{"Author"}, AuthorSort: []string{"Author, A"}, SeriesIndex: &index}
	stores := []struct {
		name string
		new  func() Backend
	}{
		{name: "filesystem", new: func() Backend { return &Store{books: []Book{original}, byID: map[string]Book{"one": original}} }},
	}
	for _, test := range stores {
		t.Run(test.name, func(t *testing.T) {
			store := test.new()
			books := store.Books()
			book, ok := store.Book("one")
			if !ok {
				t.Fatal("book not found")
			}
			books[0].Authors[0] = "Mutated"
			books[0].AuthorSort[0] = "Mutated"
			*book.SeriesIndex = 99

			freshBooks := store.Books()
			freshBook, _ := store.Book("one")
			if freshBooks[0].Authors[0] != "Author" || freshBooks[0].AuthorSort[0] != "Author, A" || *freshBook.SeriesIndex != 2 {
				t.Fatalf("stored book was mutated through a snapshot: %+v / %+v", freshBooks[0], freshBook)
			}
		})
	}
}
