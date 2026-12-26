package added

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixedClock(at *time.Time) func() time.Time {
	return func() time.Time { return *at }
}

func TestFirstScanSeedsFromFileDateAndLaterNewItemsUseFoundTime(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -40)
	path := filepath.Join(t.TempDir(), "added.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	seed := Observation{Path: "Old.epub", Size: 10, Modified: old}
	if err := store.Observe("books", []Observation{seed}); err != nil {
		t.Fatal(err)
	}
	got, ok := store.AddedAt("books", "Old.epub")
	if !ok || !got.Equal(old) {
		t.Fatalf("seeded date = %v, %v; want %v", got, ok, old)
	}

	clock = now.Add(time.Hour)
	copied := Observation{Path: "Copied.epub", Size: 20, Modified: old}
	if err := store.Observe("books", []Observation{seed, copied}); err != nil {
		t.Fatal(err)
	}
	gotOld, _ := store.AddedAt("books", "Old.epub")
	gotCopied, ok := store.AddedAt("books", "Copied.epub")
	if !gotOld.Equal(old) {
		t.Fatalf("existing item date changed to %v", gotOld)
	}
	if !ok || !gotCopied.Equal(clock) {
		t.Fatalf("new item date = %v, %v; want found time %v (not its file date %v)", gotCopied, ok, clock, old)
	}
}

func TestUnchangedScanDoesNotRewriteStateFile(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "added.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	items := []Observation{{Path: "One.epub", Size: 10, Modified: now.AddDate(0, 0, -40)}}
	if err := store.Observe("books", items); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	clock = now.Add(24 * time.Hour)
	if err := store.Observe("books", items); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("unchanged scan rewrote state file: %v -> %v", before.ModTime(), after.ModTime())
	}
}

func TestEmptyFirstScanDoesNotWriteStateFileButMarksLibrarySeen(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "added.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	if err := store.Observe("books", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("empty scan wrote state file: %v", err)
	}
	oldFileDate := now.AddDate(0, 0, -40)
	if err := store.Observe("books", []Observation{{Path: "Later.epub", Size: 10, Modified: oldFileDate}}); err != nil {
		t.Fatal(err)
	}
	got, ok := store.AddedAt("books", "Later.epub")
	if !ok || !got.Equal(clock) {
		t.Fatalf("item after an empty first scan got %v, %v; want found time %v", got, ok, clock)
	}
}

func TestRenameWithSameSizeAndDateKeepsDate(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	oldFileDate := now.AddDate(0, 0, -40)
	store, err := Open(filepath.Join(t.TempDir(), "added.json"))
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	if err := store.Observe("books", []Observation{{Path: "Seed.epub", Size: 1, Modified: oldFileDate}}); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(time.Hour)
	item := Observation{Path: "New.epub", Size: 42, Modified: oldFileDate}
	if err := store.Observe("books", []Observation{
		{Path: "Seed.epub", Size: 1, Modified: oldFileDate},
		item,
	}); err != nil {
		t.Fatal(err)
	}
	added := clock

	clock = now.Add(2 * time.Hour)
	moved := Observation{Path: "Moved/New.epub", Size: item.Size, Modified: item.Modified}
	if err := store.Observe("books", []Observation{
		{Path: "Seed.epub", Size: 1, Modified: oldFileDate},
		moved,
	}); err != nil {
		t.Fatal(err)
	}
	got, ok := store.AddedAt("books", "Moved/New.epub")
	if !ok || !got.Equal(added) {
		t.Fatalf("renamed item date = %v, %v; want %v", got, ok, added)
	}
	if _, ok := store.AddedAt("books", "New.epub"); ok {
		t.Fatal("old path still present after move")
	}
}

func TestShortMissingPeriodKeepsDateAndNinetyDaysForgets(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	oldFileDate := now.AddDate(0, 0, -40)
	store, err := Open(filepath.Join(t.TempDir(), "added.json"))
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	item := Observation{Path: "Book.epub", Size: 10, Modified: oldFileDate}
	if err := store.Observe("books", []Observation{item}); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(time.Hour)
	if err := store.Observe("books", nil); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.AddedAt("books", "Book.epub"); !ok || !got.Equal(oldFileDate) {
		t.Fatalf("briefly missing item = %v, %v; want %v", got, ok, oldFileDate)
	}
	clock = now.Add(10 * 24 * time.Hour)
	if err := store.Observe("books", []Observation{item}); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.AddedAt("books", "Book.epub"); !ok || !got.Equal(oldFileDate) {
		t.Fatalf("returned item = %v, %v; want %v", got, ok, oldFileDate)
	}
	clock = now.Add(11 * 24 * time.Hour)
	if err := store.Observe("books", nil); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(103 * 24 * time.Hour)
	if err := store.Observe("books", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.AddedAt("books", "Book.epub"); ok {
		t.Fatal("item missing for 90 days was not forgotten")
	}
}

func TestStateReloadPreservesDatesAndNewItemsUseNewClock(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	oldFileDate := now.AddDate(0, 0, -40)
	path := filepath.Join(t.TempDir(), "added.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	seed := Observation{Path: "Seed.epub", Size: 10, Modified: oldFileDate}
	if err := store.Observe("books", []Observation{seed}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(48 * time.Hour)
	reloaded.SetClock(fixedClock(&later))
	if got, ok := reloaded.AddedAt("books", "Seed.epub"); !ok || !got.Equal(oldFileDate) {
		t.Fatalf("reloaded seed date = %v, %v; want %v", got, ok, oldFileDate)
	}
	newItem := Observation{Path: "New.epub", Size: 20, Modified: oldFileDate}
	if err := reloaded.Observe("books", []Observation{seed, newItem}); err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.AddedAt("books", "New.epub"); !ok || !got.Equal(later) {
		t.Fatalf("new item date after reload = %v, %v; want %v", got, ok, later)
	}
}

func TestStationaryItemsDoNotMatchBySignature(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	published := now.AddDate(0, 0, -40)
	store, err := Open(filepath.Join(t.TempDir(), "added.json"))
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	store.SetClock(fixedClock(&clock))
	first := Observation{Path: "feed:1:ep1", Modified: published, NoMoveMatch: true}
	if err := store.Observe("podcasts", []Observation{first}); err != nil {
		t.Fatal(err)
	}
	clock = now.Add(time.Hour)
	second := Observation{Path: "feed:1:ep2", Modified: published, NoMoveMatch: true}
	if err := store.Observe("podcasts", []Observation{first, second}); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.AddedAt("podcasts", "feed:1:ep2"); !ok || !got.Equal(clock) {
		t.Fatalf("new stationary item = %v, %v; want %v", got, ok, clock)
	}
}
