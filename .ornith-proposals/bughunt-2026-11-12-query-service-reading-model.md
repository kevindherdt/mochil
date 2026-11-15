# BoboBooks Overnight Bug Hunt — 2026-11-12

## Files read
- `internal/query/service.go` (197 lines)
- `internal/reading/model.go` (158 lines)

`go vet` on both packages: clean. `go test` on both packages: pass.

## Functions checked
reading/model.go:
- `ValidFraction`, `EquivalentFraction`
- `EquivalentPosition`, `sameReflowableLocation`, `equivalentAnchor`
- `fixedLayoutPage`
- `ValidAnchor`, `ValidUpdate`, `ValidKoReaderLocator`, `ValidLocators`

query/service.go:
- `New`, `Service.Libraries`, `Service.Version`
- `(*libraryIndex).snapshot`

## Finding
No bug found.

## Verification / what was ruled out
1. `fixedLayoutPage` bracket index — the loop var is `kind` and the access is
   `locators[kind]`; verified the identifier is exactly `kind` (od -c dump),
   `go vet` compiles the reading package cleanly. Not a typo.
2. `equivalentAnchor` context gate at line 107 uses `&&` before `||`
   (`left.Prefix=="" && left.Suffix=="" || right.Prefix=="" && right.Suffix==""`),
   which parses as the intended `(left empty && ) || (right empty && )` guard,
   matching the explanatory comment. Not a precedence bug.
3. `EquivalentPosition` fixed-layout branch returns false unless BOTH sides are
   valid fixed-layout pages on the same page — confirmed against callers
   (`reading/store.go:212` conflict detection, `store_test.go:180`); tests pass.
4. `snapshot()` double-check lock — re-reads `CatalogVersion()` under the write
   lock after building the index; if it differs from the pre-snapshot version it
   recomputes recursively. Verified against the backend contract:
   `catalog.Store.CatalogVersion()` is monotonic and `Books()` returns a
   `cloneBooks(...)` copy under RLock, so no stale data is returned and no stale
   slice escapes. Locks are balanced on every return path (RLock/RUnlock on the
   cache-hit path; Lock/Unlock on the rebuild path). No resource leak or
   released-too-early.
5. `Version()` and `Libraries()` only read fields set once at construction and the
   version/initialized state fields, all under RLock. No race.
6. No nil-deref, off-by-one, or unchecked error in any validation path
   (`ValidLocators` guards count/key/total bounds; `ValidAnchor` bounds text parts).

## Proposed diff
None. Both files are clean and heavily audited; existing tests pass and vet is
clean. Recommendation: leave as-is.
