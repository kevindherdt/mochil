package web

import (
	"fmt"
	"testing"
	"time"
)

// The failure table is a cap, not a way out of the cap. When it filled, the attempt used to be dropped
// without being recorded — so a key that had never failed stayed at zero failures forever, and an
// attacker could fill 4096 keys with made-up user names (the key is address + user) and then guess a
// real account's key as often as it liked. Every attempt below is made at the same instant, so nothing
// has expired and the eviction has to fall back to dropping the oldest entry.
func TestKoSyncFailureLimitStillCountsWhenTheTableIsFull(t *testing.T) {
	t.Parallel()
	store := &koSyncStore{}
	moment := time.Unix(1_700_000_000, 0)
	store.now = func() time.Time { return moment }

	for index := 0; index < koSyncFailureTable; index++ {
		store.koSyncAttempt("10.0.0.1", fmt.Sprintf("filler-%d", index), true, false)
	}
	if len(store.failures) != koSyncFailureTable {
		t.Fatalf("setup: table holds %d entries, want %d", len(store.failures), koSyncFailureTable)
	}

	for attempt := 0; attempt < koSyncFailureLimit; attempt++ {
		store.koSyncAttempt("10.0.0.2", "target", true, false)
	}
	if !store.koSyncAttempt("10.0.0.2", "target", false, true) {
		t.Fatalf("the limit was never reached: a full table let %d wrong keys through uncounted", koSyncFailureLimit)
	}
	// One below the limit must still be allowed, or the limiter is simply "always blocked" once full.
	store2 := &koSyncStore{}
	store2.now = func() time.Time { return moment }
	for index := 0; index < koSyncFailureTable; index++ {
		store2.koSyncAttempt("10.0.0.1", fmt.Sprintf("filler-%d", index), true, false)
	}
	for attempt := 0; attempt < koSyncFailureLimit-1; attempt++ {
		store2.koSyncAttempt("10.0.0.2", "target", true, false)
	}
	if store2.koSyncAttempt("10.0.0.2", "target", false, true) {
		t.Fatal("blocked before reaching the limit")
	}
}
