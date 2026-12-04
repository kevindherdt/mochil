package catalog

import (
	"path/filepath"
	"testing"
)

// A batch reset records the books it changed so the batch's undo can put them back. It used to record every book that
// had *any* override, so a batch resetting `series` over 2000 books listed the ones that only carried a title, and the
// undo then wrote those whole records back — reverting anything edited on them between the reset and the undo.
func TestABatchResetOnlyRemembersTheBooksItChanged(t *testing.T) {
	store, err := OpenOverrideStore(filepath.Join(t.TempDir(), "o.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply("books", map[string]map[string]string{
		"titled": {"title": "Only A Title"},
		"series": {"title": "Has A Series", "series": "Dune"},
	}); err != nil {
		t.Fatal(err)
	}

	undo, err := store.ResetMany("books", map[string][]string{
		"titled": {"series"}, // nothing to reset on this one
		"series": {"series"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := store.Get("books", "titled"); !ok || value.Title != "Only A Title" {
		t.Fatalf("a book with no series was changed by a series reset: %+v", value)
	}
	if value, _ := store.Get("books", "series"); value.Series != "" || value.Title != "Has A Series" {
		t.Fatalf("the series was not cleared while the title survived: %+v", value)
	}

	// Something writes to the untouched book between the reset and the undo. That write is not the batch's to revert.
	if err := store.Apply("books", map[string]map[string]string{
		"titled": {"title": "Edited After The Reset"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if value, _ := store.Get("books", "titled"); value.Title != "Edited After The Reset" {
		t.Fatalf("the batch undo reverted a book the batch never changed: %+v", value)
	}
	if value, _ := store.Get("books", "series"); value.Series != "Dune" {
		t.Fatalf("the undo did not put the series back: %+v", value)
	}
}

// A batch where every target is a no-op must not report a change, bump the generation, or hand out an undo that
// rewrites records.
func TestABatchResetWithNothingToDoIsNotAChange(t *testing.T) {
	store, err := OpenOverrideStore(filepath.Join(t.TempDir(), "o.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply("books", map[string]map[string]string{"titled": {"title": "Only A Title"}}); err != nil {
		t.Fatal(err)
	}
	before := store.generation
	undo, err := store.ResetMany("books", map[string][]string{"titled": {"publisher"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := store.generation - before; got != 0 {
		t.Fatalf("a reset that changed nothing moved the generation by %d", got)
	}
	if err := store.Apply("books", map[string]map[string]string{"titled": {"title": "Written Later"}}); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if value, _ := store.Get("books", "titled"); value.Title != "Written Later" {
		t.Fatalf("the no-op reset's undo rewrote the record: %+v", value)
	}
}
