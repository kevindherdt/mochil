package isbn

import (
	"strings"
	"testing"
	"time"
)

// Rune offsets used to be recounted from the start of the text for every candidate, which made a long page full
// of numbers quadratic: 20,000 candidates in ~500 KB took minutes before the fix.
//
// The assertion is a ratio, not a wall-clock budget. Both measurements see the same machine under the same load,
// so a slow or contended runner cancels out; what cannot cancel out is 8× the candidates costing 64× the time
// instead of 8×. A fixed "under 5 seconds" threshold said more about the box than about the code — it failed on a
// loaded machine while the scan was linear and passing.
func TestScanCostDoesNotGrowQuadraticallyWithCandidates(t *testing.T) {
	measure := func(candidates int) time.Duration {
		var page strings.Builder
		for range candidates {
			page.WriteString("é 978-0-306-40615-7 é ")
		}
		text := page.String()
		finder := newFinder(Hints{})
		started := time.Now()
		finder.scan(text, false)
		return time.Since(started)
	}
	measure(1000) // one pass so map growth and the allocator are warm for both measurements
	small, large := measure(2500), measure(20000)
	if small <= 0 {
		small = time.Nanosecond
	}
	// 24× leaves room for cache effects at four times the working set; a per-candidate recount would be ~64×.
	if ratio := float64(large) / float64(small); ratio > 24 {
		t.Fatalf("8× the candidates cost %.1f× the time (%v for 2.5k, %v for 20k); offsets are being recounted per candidate", ratio, small, large)
	}
}
