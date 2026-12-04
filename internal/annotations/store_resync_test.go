package annotations

import (
	"path/filepath"
	"testing"
)

// A client whose cursor outlived the publication's revision counter must be resynced, not silenced: revisions
// restart when a publication's history is rebuilt, and `Revision > since` then matches nothing, forever.
func TestListResyncsAClientWhoseCursorIsAheadOfThePublication(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "annotations.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Apply("reader", "books", "one", []Change{
		{Annotation: Annotation{ID: "first", Kind: "highlight", Quote: "First quote"}},
		{Annotation: Annotation{ID: "second", Kind: "note", Note: "Second note"}},
	}); err != nil {
		t.Fatal(err)
	}

	ahead := store.List("reader", "books", "one", 99)
	if len(ahead.Applied) != 2 {
		t.Fatalf("a cursor past the revision returned %d of 2 items", len(ahead.Applied))
	}
	if ahead.Revision != 2 {
		t.Fatalf("the publication revision must still be reported: %#v", ahead)
	}

	// Catching up is not the same as resetting: a cursor at the revision still sees only what is new.
	if current := store.List("reader", "books", "one", 2); len(current.Applied) != 0 {
		t.Fatalf("a current cursor re-read %d items", len(current.Applied))
	}

	if negative := store.List("reader", "books", "one", -1); len(negative.Applied) != 2 {
		t.Fatalf("a negative cursor returned %d of 2 items", len(negative.Applied))
	}
}
