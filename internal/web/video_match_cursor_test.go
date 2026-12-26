package web

import (
	"sort"
	"testing"
)

// A match run pages by a cursor because apply=1 drops each saved match out of the list. The cursor was the item's
// title, and for movies a title is not unique: two copies of one film straddling a page boundary meant the next run
// started after every target with that name, so the second copy was never offered.
func TestATitleThatRepeatsIsNotSkippedByTheCursor(t *testing.T) {
	t.Parallel()
	targets := []videoMatchTarget{
		{id: "a", name: "Dune"},
		{id: "b", name: "Dune"},
		{id: "c", name: "Heat"},
	}
	sort.Slice(targets, func(i, j int) bool { return videoMatchKey(targets[i]) < videoMatchKey(targets[j]) })

	// One target per page, exactly what the handler does with maximumMatchesPerRequest == 1.
	seen := map[string]bool{}
	after := ""
	for page := 0; page < len(targets); page++ {
		start := 0
		if after != "" {
			start = sort.Search(len(targets), func(i int) bool { return videoMatchKey(targets[i]) > after })
		}
		if start >= len(targets) {
			break
		}
		seen[targets[start].id] = true
		after = videoMatchKey(targets[start])
	}
	for _, id := range []string{"a", "b", "c"} {
		if !seen[id] {
			t.Fatalf("target %q was never offered; the cursor skipped it (seen %v)", id, seen)
		}
	}
}

// The same run through the keys the handler emits: whatever it puts in next_after must resume exactly after that item.
func TestTheCursorResumesRightAfterTheLastTarget(t *testing.T) {
	t.Parallel()
	targets := []videoMatchTarget{{id: "a", name: "Dune"}, {id: "b", name: "Dune"}}
	after := videoMatchKey(targets[0])
	start := sort.Search(len(targets), func(i int) bool { return videoMatchKey(targets[i]) > after })
	if start != 1 {
		t.Fatalf("resuming after the first Dune landed at %d, want 1", start)
	}
}
