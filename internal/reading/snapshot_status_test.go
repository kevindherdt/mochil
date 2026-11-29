package reading

import (
	"path/filepath"
	"testing"
)

// The status filter reads Fraction, Finished, Dismissed and Status. SnapshotStatus exists so that page does not clone every
// locator in the account; it must carry those four exactly as the full snapshot does.
func TestSnapshotStatusCarriesTheShelfFactsWithoutTheLocators(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	account := "reader"
	if _, err = store.Put(account, Position{LibraryID: "books", BookID: "one", Fraction: 0.4, Status: StatusOnHold}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(account, Position{LibraryID: "books", BookID: "two", Fraction: 1, Finished: true}, 0); err != nil {
		t.Fatal(err)
	}
	full := store.Snapshot(account)
	shallow := store.SnapshotStatus(account)
	if len(full) != len(shallow) {
		t.Fatalf("%d positions in the full snapshot, %d in the shallow one", len(full), len(shallow))
	}
	for key, want := range full {
		got := shallow[key]
		if got.Fraction != want.Fraction || got.Finished != want.Finished || got.Dismissed != want.Dismissed || got.Status != want.Status {
			t.Fatalf("%s: shallow = %+v, full = %+v", key, got, want)
		}
		if got.Locators != nil || got.WebAnchor != nil || got.KoSyncDocuments != nil {
			t.Fatalf("%s: the shallow snapshot still carries the heavy fields", key)
		}
	}
}

func BenchmarkSnapshotStatusTwentyThousand(b *testing.B) {
	store, err := Open(filepath.Join(b.TempDir(), "reading.json"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	for index := 0; index < 20_000; index++ {
		id := string(rune('a'+index%26)) + string(rune('a'+index/26%26)) + string(rune('0'+index%10))
		if _, err := store.Put("reader", Position{
			LibraryID: "books", BookID: id, Fraction: 0.5,
			Locators: map[string]string{"readium": "loc"}, WebAnchor: &Anchor{Prefix: "p", Exact: "e"},
			KoSyncDocuments: []string{"doc"},
		}, 0); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("full", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			if got := store.Snapshot("reader"); len(got) == 0 {
				b.Fatal("empty")
			}
		}
	})
	b.Run("status", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			if got := store.SnapshotStatus("reader"); len(got) == 0 {
				b.Fatal("empty")
			}
		}
	})
}
