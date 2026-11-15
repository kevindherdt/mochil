# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- `internal/catalog/limits.go` (26 lines, fully read)
- `internal/catalog/overrides_apply.go` (102 lines, fully read)
- Context read for verification: `internal/catalog/overrides.go` (types + callers), `overrides_test.go`

## go vet / go test
- `go vet ./internal/catalog/` → exit 0 (clean)
- `go test ./internal/catalog/` → ok (all override tests pass)

## Functions checked
- `limits.mediaTypeForPath` — pure extension→MIME switch. No bug.
- `overrides_apply.splitOverrideList` — comma split, trim, skip empties. No bug.
- `overrides_apply.parseOverrideIdentifiers` — `strings.Cut` + scheme charset validation (`" <>&\"'/"` rejected), empty guards. No bug.
- `overrides_apply.splitOverrideAuthors` — " & " split, trim, skip empties. No bug.
- `overrides_apply.apply` — RLock/RUnlock around the map read (lock not released early; released before any mutation). Copies slices (`append([]string(nil), ...)`) and the map/`*float64`/`*int` pointer fields so the returned book shares no mutable state with the store. No bug.
- Context: `calibre.go`/`sidecar_cover.go` use `maxRemoteCoverBytes` with the `LimitReader(... +1)` + `len(data) > limit` oversize idiom, and `catalog.go` bounds `len(c.Books) > maxManifestItems`. Both correct.

## Finding
No bug found.

### What I scrutinized and ruled out
1. **AuthorSort set to `value.Authors` inside the Authors block** (`apply`, lines 60-63): `book.AuthorSort = append([]string(nil), value.Authors...)`. This is intended CoverFlow semantics — when a user sets authors with no explicit `author_sort`, the sort key mirrors the authors. The later block (lines 94-96) only overrides `AuthorSort` when `value.AuthorSort != ""`, so the two conditions are mutually precedence-resolving, not conflicting. No triggering sequence produces wrong output:
   - both set → AuthorSort = split(author_sort) (correct)
   - only authors set → AuthorSort = copy(authors) (correct mirror)
   - only author_sort set → AuthorSort = split(author_sort) (correct)
   - neither set → AuthorSort left as source book's value (correct, no override)
2. **Lock discipline**: RLock held only for the two map reads, RUnlock before all mutations. No premature release, no data race (tests + vet clean).
3. **Slice/map aliasing**: `apply` copies every slice and dereferences every pointer (`*value.Rating`, `*value.SeriesIndex`) it assigns, so the returned book never aliases store-owned mutable state.
4. **`mediaTypeForPath`**: pure function, exhaustively switched default. No off-by-one or nil path.
5. **Limit constants**: `maxManifestItems=1_000_000`, `maxRemoteCoverBytes=20<<20`; usage sites correctly detect oversize. No bug.

## Proposed diff
None.

## Why it is safe
Both target files are small, pure/defensive, vet-clean, and covered by existing tests that exercise the `apply` decorator path (`TestOverrideStorePersistsAndDecoratesBackend`, `TestOverridesCarryTheCalibreStyleFields`). No concrete bug with a real triggering sequence was found.
