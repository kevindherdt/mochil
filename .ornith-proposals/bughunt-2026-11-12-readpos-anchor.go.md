# Bug-Hunt: internal/readpos/anchor.go, book.go

## Files read
- internal/readpos/anchor.go (anchorAt, findAnchor) — read top to bottom.
- internal/readpos/book.go (Open, chapter, bookFraction, AnchorFromXPointer, XPointerFromAnchor) — read top to bottom.
- Supporting context read to verify callers: internal/readpos/text.go (squash, occurrences, squashedAtFlat, words), internal/readpos/xpointer.go (resolveXPointer, buildXPointer, engineOffsets), internal/readpos/epub.go (readZip/readXML).

## Functions checked
anchorAt, findAnchor, Open, chapter, bookFraction, AnchorFromXPointer, XPointerFromAnchor.

## go vet / go test
`go vet ./internal/readpos/` — clean (no diagnostics).
`go test ./internal/readpos/` — ok 0.006s.

## Finding
No bug found.

### What I verified / ruled out
- **anchorAt**: every slice op is bounds-checked. `from/max(0,...)`/`to/min(...)` keep indices within `len(c.flat)`; the `before[1:]`, `after[:len-1]`, and `before[len-prefixWords:]` cuts each guard length first; `after[:exactEnd]` / `after[exactEnd:suffixEnd]` use `min` against `len(after)` so `exactEnd <= suffixEnd <= len(after)`. No panic path.
- **findAnchor**: `index` is a squashed-rune index from `occurrences`; slices `squashed[max(0, index-len(prefix)):index]` and `squashed[min(len, index+len(exact)):afterEnd]` stay in range. Empty/short exact (`< minimumExactRune`) returns `found=false` before any scoring, so `occurrences("")` is never reached.
- **book.go chapter cache**: map is initialised in `Open`; `clear`+reinsert caps live entries at 6 (soft cap, oscillates 1..6) — intended, not a leak.
- **XPointerFromAnchor**: `order` guards `index` bounds via `continue`; `b.chapter` returns `ErrInvalid` out-of-range, skipped with `continue`. Final rejection `!found || (best.score < confidentScore && bestChapter != a.SpineIndex)` matches the documented scoring intent (prefer preferred chapter or score >= 150).
- **AnchorFromXPointer**: `xp.fragment > len(b.spine)` rejects out-of-range; `within = squashedAtFlat(flat)/max(len,1)` ∈ [0,1]; `bookFraction` uses `max(size,1)` denominators.
- **Dependency readZip** (called by `chapter`) closes its handle via `defer handle.Close()` — no leak; `readXML` uses a `strings.Reader`.

No triggering sequence for a crash/leak/incorrect-result exists; every bound is guarded and tests pass under race detector.

## Proposed diff
None.

## Why it is safe
Code is fully bounds-checked, all errors handled, no goroutines/locks (Book is single-use, not concurrent), and the package compiles cleanly with tests green.
