package catalog

import (
	"path/filepath"
	"testing"
)

// One editor action is one persisted change. Resetting a batch book by book meant up to a couple of
// thousand writes, each an fsync plus a directory sync, all under the store's lock — so the request took
// seconds and readers could see the batch half applied between them.
func TestResetManyClearsAWholeBatchInOneChange(t *testing.T) {
	store, err := OpenOverrideStore(filepath.Join(t.TempDir(), "o.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply("books", map[string]map[string]string{
		"one":   {"title": "Edited One", "series": "S"},
		"two":   {"title": "Edited Two"},
		"three": {"title": "Edited Three", "tags": "a,b"},
	}); err != nil {
		t.Fatal(err)
	}
	before := store.generation

	undo, err := store.ResetMany("books", map[string][]string{
		"one":   nil,               // every field
		"two":   {"title"},         // just the title
		"three": {"title", "tags"}, // named fields
	})
	if err != nil {
		t.Fatal(err)
	}
	// One batch means one generation bump: a reader either sees the batch or does not.
	if got := store.generation - before; got != 1 {
		t.Fatalf("generation moved by %d, want exactly 1 — the batch was persisted per book", got)
	}
	for _, id := range []string{"one", "two", "three"} {
		value, ok := store.Get("books", id)
		if !ok {
			continue
		}
		if value.Title != "" {
			t.Fatalf("%s still carries an edited title: %#v", id, value)
		}
	}
	if value, ok := store.Get("books", "one"); ok {
		t.Fatalf("a record with every field cleared should be gone, not empty: %#v", value)
	}
	if err := undo(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if value, _ := store.Get("books", "one"); value.Title != "Edited One" || value.Series != "S" {
		t.Fatalf("undo did not restore one: %#v", value)
	}
	if value, _ := store.Get("books", "three"); value.Title != "Edited Three" || len(value.Tags) == 0 {
		t.Fatalf("undo did not restore three: %#v", value)
	}
}

// An unknown field anywhere in the batch is rejected before anything is written: a half-applied batch that
// then fails validation is the state this method exists to avoid.
func TestResetManyRejectsAnUnknownFieldBeforeWriting(t *testing.T) {
	store, err := OpenOverrideStore(filepath.Join(t.TempDir(), "o.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply("books", map[string]map[string]string{"one": {"title": "Edited"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ResetMany("books", map[string][]string{"one": {"nonsense"}}); err == nil {
		t.Fatal("wanted an unsupported-field error")
	}
	if value, _ := store.Get("books", "one"); value.Title != "Edited" {
		t.Fatalf("the rejected batch still changed the store: %#v", value)
	}
}
