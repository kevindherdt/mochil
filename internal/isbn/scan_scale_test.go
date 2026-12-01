package isbn

import (
	"strings"
	"testing"
	"time"
)

// Rune offsets used to be recounted from the start of the text for every candidate, which made a long
// page full of numbers quadratic. 20,000 candidates in ~500 KB took minutes before the fix.
func TestScanCostDoesNotGrowQuadraticallyWithCandidates(t *testing.T) {
	var page strings.Builder
	for i := 0; i < 20000; i++ {
		page.WriteString("é 978-0-306-40615-7 é ")
	}
	finder := newFinder(Hints{})
	started := time.Now()
	finder.scan(page.String(), false)
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("scan took %v for 20k candidates; offsets are being recounted", elapsed)
	}
}
