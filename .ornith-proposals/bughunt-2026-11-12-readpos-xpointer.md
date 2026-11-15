# Overnight bug-hunt — 2026-11-12

## Files read
- internal/readpos/xpointer.go (full, 329 lines)
- internal/safely/safely.go (full, 118 lines)
- internal/readpos/text.go (read for verification of chapterText fields / indexing assumptions)

## Functions checked
xpointer.go: parseXPointer, blockEdge, siblingAt, addressable, addressableTexts, engineOffsets, flatIndex, firstTextFlat, resolveXPointer, skipSpace, nthElement, buildXPointer, elementSegment.
safely.go: record, Failures, Recover, Run, Keep, nextDelay, attempt.

## Tooling
- go vet ./internal/readpos/ ./internal/safely/ → clean
- go test ./internal/readpos/ ./internal/safely/ → both ok (corpus round-trip included)

## Finding
No bug found.

## Ruled out
- **safely.Keep nil-deref (`failures[what].Restarts++`, line 99)**: only reachable after `attempt` returns `panicked=true`; `attempt` sets that only inside its deferred recover, which always calls `record`, which creates the map entry. So the entry is non-nil. No other delete path exists in the package.
- **engineOffsets whitespace collapsing**: `offsets[i]=count` recorded before processing r[i]; the drop condition `(i>=lastSignificant) || (count==0 && dropLeading) || inSpace` correctly drops trailing-space-of-block, leading-space-of-block, and collapses runs of internal spaces to one. offsets is monotonic non-decreasing so `sort.SearchInts` in resolveXPointer is valid. Corpus round-trip covers this.
- **U+00AD soft-hyphen** on xpointer.go:181 is the actual U+00AD (`0xC2 0xAD`) rune literal — correct.
- **skipSpace byte-vs-rune**: c.flat is []rune, so `c.flat[index]` and `len(c.flat)` are rune-based throughout; no multibyte indexing bug.
- **Keep delay reset** (`time.Since(started) > healthyFor` → delay=firstDelay) is the documented healthy-worker heuristic, not a bug.
- record's `message[:200]` truncation is by bytes but is cosmetic string handling, not a crash.
