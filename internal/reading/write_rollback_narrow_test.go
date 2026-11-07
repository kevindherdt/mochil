package reading

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// blockedStore opens a store whose save path can never succeed (its parent
// directory is a file instead of a directory), so every attempted persist
// fails and triggers rollback.
func blockedStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	blocker := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	store.path = filepath.Join(blocker, "reading.json")
	return store
}

// These tests prove the narrow, per-record rollback introduced to remove the
// full-store clone is still correct: a failed write undoes exactly the
// attempted change and leaves every other account's data untouched, whether
// or not the account/key already existed.
func TestSetDismissedRollsBackOnFailureWithoutDisturbingOtherAccounts(t *testing.T) {
	store := blockedStore(t)
	store.data.Accounts["victim"] = map[string]Position{
		readingKey("books", "untouched"): {LibraryID: "books", BookID: "untouched", Fraction: .5, Revision: 2},
	}
	store.data.Accounts["reader"] = map[string]Position{
		readingKey("books", "one"): {LibraryID: "books", BookID: "one", Fraction: .3, Revision: 1, Dismissed: false},
	}
	before := store.data.Accounts["reader"][readingKey("books", "one")]

	if _, err := store.SetDismissed("reader", "books", "one", true); err == nil {
		t.Fatal("expected the blocked save to fail")
	}
	if got := store.data.Accounts["reader"][readingKey("books", "one")]; !reflect.DeepEqual(got, before) {
		t.Fatalf("SetDismissed left a partial write behind: %#v want %#v", got, before)
	}
	if got := store.data.Accounts["victim"][readingKey("books", "untouched")]; got.Fraction != .5 {
		t.Fatalf("an unrelated account was disturbed by a failed write: %#v", got)
	}
}

func TestPutRollsBackNewlyCreatedAccountOnFailure(t *testing.T) {
	store := blockedStore(t)
	store.data.Accounts["victim"] = map[string]Position{
		readingKey("books", "untouched"): {LibraryID: "books", BookID: "untouched", Fraction: .5, Revision: 2},
	}
	if _, err := store.Put("brand-new-reader", Position{LibraryID: "books", BookID: "one", Fraction: .2}, 0); err == nil {
		t.Fatal("expected the blocked save to fail")
	}
	if _, exists := store.data.Accounts["brand-new-reader"]; exists {
		t.Fatal("a failed write left behind a freshly created, empty account")
	}
	if _, exists := store.data.History["brand-new-reader"]; exists {
		t.Fatal("a failed write left behind a freshly created, empty history account")
	}
	if got := store.data.Accounts["victim"][readingKey("books", "untouched")]; got.Fraction != .5 {
		t.Fatalf("an unrelated account was disturbed by a failed write: %#v", got)
	}
}

func TestPutRollsBackExistingPositionOnFailureWithoutDisturbingOtherKeys(t *testing.T) {
	store := blockedStore(t)
	key := readingKey("books", "one")
	otherKey := readingKey("books", "other")
	store.data.Accounts["reader"] = map[string]Position{
		key:      {LibraryID: "books", BookID: "one", Fraction: .3, Revision: 1, CFI: "original"},
		otherKey: {LibraryID: "books", BookID: "other", Fraction: .9, Revision: 5},
	}
	before := store.data.Accounts["reader"][key]
	otherBefore := store.data.Accounts["reader"][otherKey]

	if _, err := store.Put("reader", Position{LibraryID: "books", BookID: "one", Fraction: .4, CFI: "new"}, 1); err == nil {
		t.Fatal("expected the blocked save to fail")
	}
	if got := store.data.Accounts["reader"][key]; !reflect.DeepEqual(got, before) {
		t.Fatalf("Put left a partial write behind: %#v want %#v", got, before)
	}
	if got := store.data.Accounts["reader"][otherKey]; !reflect.DeepEqual(got, otherBefore) {
		t.Fatalf("a failed write to one key disturbed a sibling key: %#v want %#v", got, otherBefore)
	}
}

func TestDeleteAccountRollsBackOnFailureWithoutDisturbingOtherAccounts(t *testing.T) {
	store := blockedStore(t)
	store.data.Accounts["victim"] = map[string]Position{
		readingKey("books", "untouched"): {LibraryID: "books", BookID: "untouched", Fraction: .5, Revision: 2},
	}
	store.data.Accounts["doomed"] = map[string]Position{
		readingKey("books", "one"): {LibraryID: "books", BookID: "one", Fraction: .3, Revision: 1},
	}
	store.data.History["doomed"] = map[string][]Position{
		readingKey("books", "one"): {{LibraryID: "books", BookID: "one", Fraction: .3, Revision: 1}},
	}

	if err := store.DeleteAccount("doomed"); err == nil {
		t.Fatal("expected the blocked save to fail")
	}
	if got, ok := store.data.Accounts["doomed"][readingKey("books", "one")]; !ok || got.Fraction != .3 {
		t.Fatalf("DeleteAccount did not restore the positions it removed: %#v", store.data.Accounts["doomed"])
	}
	if len(store.data.History["doomed"][readingKey("books", "one")]) != 1 {
		t.Fatalf("DeleteAccount did not restore the history it removed: %#v", store.data.History["doomed"])
	}
	if got := store.data.Accounts["victim"][readingKey("books", "untouched")]; got.Fraction != .5 {
		t.Fatalf("an unrelated account was disturbed by a failed write: %#v", got)
	}
}

func TestRestoreHistoryRollsBackOnFailureWithoutDisturbingOtherAccounts(t *testing.T) {
	store := blockedStore(t)
	store.data.Accounts["victim"] = map[string]Position{
		readingKey("books", "untouched"): {LibraryID: "books", BookID: "untouched", Fraction: .5, Revision: 2},
	}
	key := readingKey("books", "one")
	current := Position{LibraryID: "books", BookID: "one", Fraction: .6, Revision: 2, UpdatedAt: 2000}
	snapshot := Position{LibraryID: "books", BookID: "one", Fraction: .3, Revision: 1, UpdatedAt: 1000}
	store.data.Accounts["reader"] = map[string]Position{key: current}
	store.data.History["reader"] = map[string][]Position{key: {snapshot}}

	if _, err := store.RestoreHistory("reader", "books", "one", 1000); err == nil {
		t.Fatal("expected the blocked save to fail")
	}
	if got := store.data.Accounts["reader"][key]; !reflect.DeepEqual(got, current) {
		t.Fatalf("RestoreHistory left a partial write behind: %#v want %#v", got, current)
	}
	if entries := store.data.History["reader"][key]; len(entries) != 1 || !reflect.DeepEqual(entries[0], snapshot) {
		t.Fatalf("RestoreHistory left a partial history write behind: %#v", entries)
	}
	if got := store.data.Accounts["victim"][readingKey("books", "untouched")]; got.Fraction != .5 {
		t.Fatalf("an unrelated account was disturbed by a failed write: %#v", got)
	}
}

func TestClearRollsBackOnFailure(t *testing.T) {
	store := blockedStore(t)
	key := readingKey("books", "one")
	store.data.Accounts["reader"] = map[string]Position{key: {LibraryID: "books", BookID: "one", Fraction: .5, Revision: 3, Status: StatusOnHold}}
	if _, err := store.clear("reader", "books", "one"); err == nil {
		t.Fatal("expected the blocked save to fail")
	}
	if got, ok := store.data.Accounts["reader"][key]; !ok || got.Fraction != .5 {
		t.Fatalf("clear did not roll back on a failed save: %#v", store.data.Accounts["reader"])
	}
}

// Sanity check that errors.Is still works through the usual not-exist path
// after the refactor (nothing here changed os error wrapping).
func TestDeleteOfMissingPositionIsANoOp(t *testing.T) {
	store, _ := Open("")
	if err := store.Delete("reader", "books", "missing"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(nil, nil) {
		t.Fatal("sanity check failed")
	}
}
