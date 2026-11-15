# Bug-hunt: internal/isbn (evidence.go, extract.go) — 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/isbn/evidence.go (full, 51 lines)
- /mnt/data/DEV/opds/internal/isbn/extract.go (full, 376 lines)
- Context read for verification: isbn.go, isbn_test.go, ask.go, and epubread.go (Open/Text/ZIP/lifecycle).

## Functions checked
- evidence.go: ExtractEvidence, FindIn
- extract.go: normalizeRun, finder.add, finder.scan, finder.keepFront, finder.result, Extract, extractEPUB, searchEPUB, isCopyrightDocument, extractComic, comicGTIN
- Supporting (read-only): Normalize/Clean/valid13/valid10/check13 (isbn.go); Package.Text lifecycle (epubread.go)

## Results
`go vet ./internal/isbn/` — clean. `go test ./internal/isbn/` — ok (all pass).

## Finding: No bug found.

Every bug category in the brief was checked and ruled out with an explicit reasoning path:

- Race: `finder` is created fresh inside searchEPUB and never escapes the single Extract call; scan/keepFront/add run in a sequential loop (no goroutines — verified: no `go func`/WaitGroup in internal/isbn). The only mutex is epubread.seekReaderAt.ReadAt, used correctly to serialize concurrent ReadAt on the shared file. No shared mutable state across goroutines.
- Resource leak: the only file/reader opened in these files is comicGTIN (entry.Open with defer reader.Close()) and epubread.Text (defer reader.Close(), 4MB LimitReader). Package/Text/Result/Evidence are value types holding strings/slices — no leaked handle. ZIP()/Open() return in-memory zip.Reader/metadata only.
- Nil-deref: in searchEPUB, f.add(...) always inserts the key when absent, so the immediately-following f.found[isbn].inMetadata = true is always non-nil. comicGTIN returns ("", false) on entry.Open error rather than dereferencing.
- Off-by-one / slice bounds in scan: h.start/h.end are rune offsets (len([]rune(...))), and every slice — runes[max(0,h.start-windowRunes):min(len(runes),h.end+windowRunes)], runes[h.end:min(len(runes),after)], runes[before:h.start] — is clamped to [0,len(runes)]. before is bounded above by h.start (max starts at h.start-windowRunes/2 ≤ h.start, then max'd with hits[index-1].end ≤ h.start, since FindAllStringIndex returns non-overlapping matches), so no underflow.
- normalizeRun: with len(groups)==0 the outer loop length := len(groups)-1 == -1 never enters (signed int, not uint, so no underflow); returns ("", false).
- keepFront: room guard `if room <= 0 { return }` prevents negative/overflow truncation.
- result(): determinism is preserved by the score-desc then ISBN-asc sort; repeated/confirmed additions are additive, intentional signals.

Ruled-out false positives (do not propose fixes):
- `f.found[isbn].inMetadata = true` after add() — not a nil-deref; add() guarantees the entry exists.
- `m[1]+m[2]` volume concatenation — a single regex match uses exactly one alternative, so exactly one group is non-empty; ParseFloat("") is guarded by err check.
- `(?i)` inline flags in candidatePattern/volumeWords/etc. — valid Go regexp syntax; vet compiled and tests exercised the matches.

## Proposed diff
None.

## Why it is safe
No behavioral change is warranted. The code is correct and already covered by isbn_test.go (metadata priority, close-call ambiguity, volume parsing, comic GTIN, label isolation, unsupported/broken formats), all passing.
