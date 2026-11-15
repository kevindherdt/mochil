# BoboBooks overnight bug-hunt (2026-11-12)

## Files read
- internal/web/hermes_library.go (224 lines)
- internal/web/hermes_memory.go (176 lines)

## go vet / go test
`go vet ./internal/web/` — clean. `go test ./internal/web/` — ok (cached).
Existing tests exercising these files: hermes_library_test.go, hermes_polish_test.go, hermes_http_test.go, hermes_library_switch_test.go.

## Functions checked
hermes_library.go: hermesPlayWords, searchTokens, editDistance, wordFits, matchAudioItems, matchAudioPass, hermesPlayLookup, hermesQuickReply, hermesCardsEvent.
hermes_memory.go: hermesMemoryBase, cleanMemoryText, hermesMemories, hermesRemember.

## Finding
No bug found.

## What I ruled out
- hermesQuickReply(cards) indexes cards[0] (line 211). It is only called at line 204 inside hermesPlayLookup, which returns hermesQuickReply only after the `len(cards) > 0` guard at lines 201–203. Safe.
- hermesCardsEvent(cards) is called at hermes_http.go:441 under `if cards, ... := m.hermesPlayLookup(...); len(cards) > 0`. Guarded; and it only marshals the slice (no indexing), so even an empty slice would not panic.
- matchAudioItems limit: hermesPlayLookup passes maximumHermesCards-len(cards) and skips libraries once len(cards) >= maximumHermesCards, so limit is always >= 1 and never overflows (line 167 `len(found) > limit` guard). Tests cover limit=1.
- hermesMemories/hermesRemember: ctx canceled via defer, response.Body deferred-close, error branches all return before the close, body sizes bounded (4 MB / 64 KB), remember length counted in runes (<= 4000), offset only set when > 0. No leak or off-by-one.
- editDistance: correct row/col init (`previous[j]=j`, `current[0]=i`) and cost logic; handles empty inputs (returns len of the other string).

## Proposed diff
None.

## Why it is safe
Code is already heavily audited; both handlers use the standard timeout/defer-close pattern, all error paths return before derefer, and the two slice-index call sites are guarded by explicit non-empty checks that the tests also verify.
