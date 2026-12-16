package reading

import (
	"testing"
	"time"
)

// A book moved into a library where the reader already has a place used to overwrite that place, and the
// undo — which is only the inverse move — could not bring it back: the displaced position and its history
// were gone for good. The undo still moves rather than restoring a snapshot, so progress made after the
// transfer survives; it just also puts back what it displaced.
func TestTransferGivesBackThePositionItDisplaced(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	sourceKey := readingKey("from", "book")
	destinationKey := readingKey("to", "moved")
	store.data.Accounts["reader"] = map[string]Position{
		sourceKey:      {LibraryID: "from", BookID: "book", Fraction: .1, Revision: 4},
		destinationKey: {LibraryID: "to", BookID: "moved", Fraction: .9, Revision: 7},
	}
	store.data.History["reader"] = map[string][]Position{
		destinationKey: {{LibraryID: "to", BookID: "moved", Fraction: .5, Revision: 2}},
	}

	undo, err := store.Transfer("from", "to", map[string]string{"book": "moved"})
	if err != nil {
		t.Fatal(err)
	}
	if got := store.data.Accounts["reader"][destinationKey].Fraction; got != .1 {
		t.Fatalf("the moved book should carry the source position (.1), got %v", got)
	}
	if err := undo(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	restored, ok := store.data.Accounts["reader"][destinationKey]
	if !ok {
		t.Fatal("the displaced position was not restored — the destination reader lost their place")
	}
	if restored.Fraction != .9 || restored.Revision != 7 {
		t.Fatalf("restored %#v, want fraction .9 revision 7", restored)
	}
	if entries := store.data.History["reader"][destinationKey]; len(entries) != 1 || entries[0].Fraction != .5 {
		t.Fatalf("the displaced history was not restored: %#v", entries)
	}
	if _, ok := store.data.Accounts["reader"][sourceKey]; !ok {
		t.Fatal("the undo did not move the book back to its source library")
	}
}

// The undo restores displaced history into the account's History map. When the account was cleared between the
// move and the undo, that map is gone — and assigning into a nil map panics, which turned the editor's "undo"
// into a 500 instead of a rollback.
func TestUndoAfterTheAccountWasClearedDoesNotPanic(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	sourceKey := readingKey("from", "book")
	destinationKey := readingKey("to", "moved")
	store.data.Accounts["reader"] = map[string]Position{
		sourceKey:      {LibraryID: "from", BookID: "book", Fraction: .1, Revision: 4},
		destinationKey: {LibraryID: "to", BookID: "moved", Fraction: .9, Revision: 7},
	}
	store.data.History["reader"] = map[string][]Position{
		destinationKey: {{LibraryID: "to", BookID: "moved", Fraction: .5, Revision: 2}},
	}
	undo, err := store.Transfer("from", "to", map[string]string{"book": "moved"})
	if err != nil {
		t.Fatal(err)
	}
	delete(store.data.Accounts, "reader")
	delete(store.data.History, "reader")

	if err := undo(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if entries := store.data.History["reader"][destinationKey]; len(entries) != 1 || entries[0].Fraction != .5 {
		t.Fatalf("the displaced history was not put back: %#v", entries)
	}
}

// Chained ids (a→b, b→c) used to depend on map iteration order: the second iteration read what the first
// had already written. Every source is now read from the snapshot taken before the move.
func TestTransferOfChainedIDsIsOrderIndependent(t *testing.T) {
	build := func() *Store {
		store, err := Open("")
		if err != nil {
			t.Fatal(err)
		}
		store.data.Accounts["reader"] = map[string]Position{
			readingKey("from", "a"): {LibraryID: "from", BookID: "a", Fraction: .3},
			readingKey("from", "b"): {LibraryID: "from", BookID: "b", Fraction: .6},
		}
		return store
	}
	first := build()
	if _, err := first.Transfer("from", "to", map[string]string{"a": "b", "b": "c"}); err != nil {
		t.Fatal(err)
	}
	// a lands on b and b lands on c, both from pre-move state, whatever order the map is walked in.
	if got := first.data.Accounts["reader"][readingKey("to", "b")].Fraction; got != .3 {
		t.Fatalf("to/b = %v, want .3 (the position of a)", got)
	}
	if got := first.data.Accounts["reader"][readingKey("to", "c")].Fraction; got != .6 {
		t.Fatalf("to/c = %v, want .6 (the position of b)", got)
	}
	for attempt := 0; attempt < 50; attempt++ {
		again := build()
		if _, err := again.Transfer("from", "to", map[string]string{"a": "b", "b": "c"}); err != nil {
			t.Fatal(err)
		}
		if got := again.data.Accounts["reader"][readingKey("to", "b")].Fraction; got != .3 {
			t.Fatalf("attempt %d: to/b = %v, want .3 — the result depends on iteration order", attempt, got)
		}
	}
}

// A KOReader push revives a book (that is why it clears Dismissed), but Parked() reads Status alone, so a
// book that was marked dropped stayed out of Continue even though it was no longer dismissed — the exact
// state SetDismissed(false) goes out of its way to avoid.
func TestKoSyncPushClearsTheParkedStatus(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put("reader", Position{LibraryID: "books", BookID: "a1", Fraction: .2}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetStatus("reader", "books", "a1", StatusDropped); err != nil {
		t.Fatal(err)
	}
	updated, err := store.RecordKoSync("reader", "books", "a1", SyncProgress{Percentage: .5, Timestamp: 10}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "" {
		t.Fatalf("status = %q, want empty: a book being read is no longer dropped", updated.Status)
	}
	if updated.Parked() {
		t.Fatal("the book is still parked, so Continue will not show it")
	}
}

// The finish date is when the book was finished, not when it was last synced. KOReader pushes on every
// close with a fresh timestamp, so this used to move forward on every sync of a finished book.
func TestRepeatedKoSyncPushesKeepTheOriginalFinishDate(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.RecordKoSync("reader", "books", "a1", SyncProgress{Percentage: 1, Timestamp: 10}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.FinishedAt == 0 {
		t.Fatal("finishing the book did not record a finish date")
	}
	time.Sleep(2 * time.Millisecond)
	second, err := store.RecordKoSync("reader", "books", "a1", SyncProgress{Percentage: 1, Timestamp: 20}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if second.FinishedAt != first.FinishedAt {
		t.Fatalf("finish date moved from %d to %d on a second push", first.FinishedAt, second.FinishedAt)
	}
	// Re-reading and finishing again is a new finish, not a stale one.
	if _, err := store.Put("reader", Position{LibraryID: "books", BookID: "a1", Fraction: .4}, second.Revision); err != nil {
		t.Fatal(err)
	}
	third, err := store.RecordKoSync("reader", "books", "a1", SyncProgress{Percentage: 1, Timestamp: 30}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if third.FinishedAt == first.FinishedAt {
		t.Fatal("finishing the book a second time kept the old date")
	}
}

// The same guarantee as the annotation store: undo must move back only the
// positions the transfer actually carried, never a resident position at a
// target key whose source book had no place.
func TestTransferUndoLeavesUntouchedTargetPositions(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	store.data.Accounts["reader"] = map[string]Position{
		readingKey("from", "one"): {LibraryID: "from", BookID: "one", Fraction: .2, Revision: 1},
		readingKey("to", "new2"):  {LibraryID: "to", BookID: "new2", Fraction: .8, Revision: 2},
	}
	undo, err := store.Transfer("from", "to", map[string]string{"one": "new1", "two": "new2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.data.Accounts["reader"][readingKey("to", "new2")]; !ok || got.Fraction != .8 {
		t.Fatalf("undo disturbed a target position the transfer never carried: %#v", store.data.Accounts["reader"])
	}
	if got, ok := store.data.Accounts["reader"][readingKey("from", "two")]; ok {
		t.Fatalf("undo moved an untouched target position into the source library: %#v", got)
	}
	if got, ok := store.data.Accounts["reader"][readingKey("from", "one")]; !ok || got.Fraction != .2 {
		t.Fatalf("undo did not return the moved position: %#v", store.data.Accounts["reader"])
	}
}
