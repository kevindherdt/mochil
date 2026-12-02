package filefacts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// keepSettled is the caller-side policy these tests pin: a result that has settled a fact is never
// downgraded by a later unresolved result for the same version of the same file.
func keepSettled(incoming found) func(found, bool) found {
	return func(stored found, haveStored bool) found {
		if haveStored && stored.Own != "" && incoming.Own == "" {
			return stored
		}
		return incoming
	}
}

var at = time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)

func newStore(t *testing.T) *Store[found] {
	t.Helper()
	store, err := Open[found]("")
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func entries(store *Store[found], library, book string) int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return len(store.data.Books[library][book])
}

// TestAnUnresolvedResultNeverDowngradesASettledOne covers the same-version merge: two jobs filed
// the same file, one settled an ISBN and one could not, and the settled answer must survive.
func TestAnUnresolvedResultNeverDowngradesASettledOne(t *testing.T) {
	store := newStore(t)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "9780306406157"}))
	store.Update("lib", "a", 10, at, keepSettled(found{}))
	if got, ok := store.Get("lib", "a", 10, at); !ok || got.Own != "9780306406157" {
		t.Fatalf("a settled answer was downgraded by an unresolved one: %v %v", got, ok)
	}
	if n := entries(store, "lib", "a"); n != 1 {
		t.Fatalf("one version must stay one entry, got %d", n)
	}
}

// TestEqualDateWithADifferentSizeKeepsBothVersions pins that the version key is the pair, not the
// date: a replaced file that kept its mtime is still a different file.
func TestEqualDateWithADifferentSizeKeepsBothVersions(t *testing.T) {
	store := newStore(t)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "first"}))
	store.Update("lib", "a", 11, at, keepSettled(found{Own: "second"}))
	if got, ok := store.Get("lib", "a", 10, at); !ok || got.Own != "first" {
		t.Fatalf("the older version was dropped: %v %v", got, ok)
	}
	if got, ok := store.Get("lib", "a", 11, at); !ok || got.Own != "second" {
		t.Fatalf("the newer version was dropped: %v %v", got, ok)
	}
}

// TestAnUnresolvedNewVersionIsServedAndNotAskedAgain is the negative-caching case: the file changed,
// the run asked and could not settle it, and the second run must find that answer instead of asking
// the same question again.
func TestAnUnresolvedNewVersionIsServedAndNotAskedAgain(t *testing.T) {
	store := newStore(t)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "settled-v1"}))
	store.Update("lib", "a", 20, at.Add(time.Hour), keepSettled(found{}))
	asked, ok := store.Get("lib", "a", 20, at.Add(time.Hour))
	if !ok {
		t.Fatal("the unresolved answer for the new version must be served, or every run asks again")
	}
	if asked.Own != "" {
		t.Fatalf("the new version must not inherit the old settled answer: %q", asked.Own)
	}
	if got, ok := store.Get("lib", "a", 10, at); !ok || got.Own != "settled-v1" {
		t.Fatalf("the previous version must still be served: %v %v", got, ok)
	}
}

// TestEvictionHoldsAtTwoVersions keeps the cache bounded: a third version evicts the one written
// longest ago, and only that one.
func TestEvictionHoldsAtTwoVersions(t *testing.T) {
	store := newStore(t)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "v1"}))
	store.Update("lib", "a", 20, at.Add(time.Hour), keepSettled(found{Own: "v2"}))
	store.Update("lib", "a", 30, at.Add(2*time.Hour), keepSettled(found{Own: "v3"}))
	if n := entries(store, "lib", "a"); n != 2 {
		t.Fatalf("the cache must stay bounded at two versions, got %d", n)
	}
	if _, ok := store.Get("lib", "a", 10, at); ok {
		t.Fatal("the least recently written version should have been evicted")
	}
	for _, version := range []struct {
		size int64
		at   time.Time
	}{{20, at.Add(time.Hour)}, {30, at.Add(2 * time.Hour)}} {
		if _, ok := store.Get("lib", "a", version.size, version.at); !ok {
			t.Fatalf("version %d was evicted but should still be served", version.size)
		}
	}
}

// TestThreeWritersStaySafeAndRetentionReturns covers the case the cap cannot promise: three snapshots
// in flight can evict the live entry, which is acceptable bounded-cache behaviour as long as an
// exact-version Get is always safe and retention returns once the writers stop.
func TestThreeWritersStaySafeAndRetentionReturns(t *testing.T) {
	store := newStore(t)
	v2 := at.Add(time.Hour)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "settled-v1"}))
	store.Update("lib", "a", 20, v2, keepSettled(found{})) // unresolved, the answer a second run wants
	store.Update("lib", "a", 30, at.Add(2*time.Hour), keepSettled(found{Own: "v3"}))
	store.Update("lib", "a", 40, at.Add(3*time.Hour), keepSettled(found{})) // a late stale snapshot

	if got, ok := store.Get("lib", "a", 20, v2); ok && got.Own != "" {
		t.Fatalf("an exact-version Get may miss after eviction, but must never serve another version: %q", got.Own)
	}
	// Writers quiesce: the live version is filed once more and must be retained again.
	store.Update("lib", "a", 20, v2, keepSettled(found{}))
	if _, ok := store.Get("lib", "a", 20, v2); !ok {
		t.Fatal("once the writers stop, the live version must be retained again")
	}
	if n := entries(store, "lib", "a"); n > 2 {
		t.Fatalf("the cap must hold under three writers, got %d", n)
	}
}

// TestAVersionOneFileStillLoads proves the migration: a file written by the previous binary reads as a
// one-element set, and saving it writes the new format.
func TestAVersionOneFileStillLoads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "facts.json")
	old := map[string]any{
		"version": 1,
		"books": map[string]any{
			"lib": map[string]any{
				"a": map[string]any{"value": map[string]any{"own": "9780306406157"}, "size": 10, "modified": at},
			},
		},
	}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open[found](path)
	if err != nil {
		t.Fatalf("a version-1 file must still load, not read as unreadable: %v", err)
	}
	if got, ok := store.Get("lib", "a", 10, at); !ok || got.Own != "9780306406157" {
		t.Fatalf("the version-1 entry was lost: %v %v", got, ok)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(saved, &envelope); err != nil || envelope.Version != 2 {
		t.Fatalf("Save must write the new format, got version %d (%v)", envelope.Version, err)
	}
	again, err := Open[found](path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := again.Get("lib", "a", 10, at); !ok || got.Own != "9780306406157" {
		t.Fatalf("the migrated entry did not survive a save and reload: %v %v", got, ok)
	}
}

// TestRekeyMovesTheFactInsteadOfDuplicatingIt: embedding metadata rewrites the file, and the fact is
// still true of the new bytes, so it moves rather than being filed twice.
func TestRekeyMovesTheFactInsteadOfDuplicatingIt(t *testing.T) {
	store := newStore(t)
	later := at.Add(time.Hour)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "9780306406157"}))
	if !store.Rekey("lib", "a", 10, at, 11, later, func(moved, existing found, haveExisting bool) found { return moved }) {
		t.Fatal("rekey must report the fact it moved")
	}
	if n := entries(store, "lib", "a"); n != 1 {
		t.Fatalf("a rekey must leave one entry, not %d", n)
	}
	if _, ok := store.Get("lib", "a", 10, at); ok {
		t.Fatal("the old version must not be served after the file was rewritten")
	}
	if got, ok := store.Get("lib", "a", 11, later); !ok || got.Own != "9780306406157" {
		t.Fatalf("the fact did not move to the new version: %v %v", got, ok)
	}
}

// TestRekeyNeverDisplacesASettledFact: a concurrent job may already have settled the new version, and
// moving an older fact onto it must not overwrite that settlement.
func TestRekeyNeverDisplacesASettledFact(t *testing.T) {
	store := newStore(t)
	later := at.Add(time.Hour)
	store.Update("lib", "a", 10, at, keepSettled(found{Own: "from-the-embed"}))
	store.Update("lib", "a", 11, later, keepSettled(found{Own: "from-a-concurrent-job"}))
	store.Rekey("lib", "a", 10, at, 11, later, func(moved, existing found, haveExisting bool) found {
		if haveExisting && existing.Own != "" {
			return existing
		}
		return moved
	})
	if got, ok := store.Get("lib", "a", 11, later); !ok || got.Own != "from-a-concurrent-job" {
		t.Fatalf("a rekey overwrote a settled fact: %v %v", got, ok)
	}
	if n := entries(store, "lib", "a"); n != 1 {
		t.Fatalf("the moved source must be dropped even when it does not win, got %d entries", n)
	}
}
