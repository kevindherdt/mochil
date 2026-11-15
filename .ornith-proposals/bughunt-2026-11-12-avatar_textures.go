# BoboBooks Overnight Bug-Hunt — 2026-11-12

## Files read
- `internal/web/avatar_textures.go` (full, 95 lines)
- `internal/web/catalogue_http.go` (full, 412 lines)

## go checks
`go vet ./internal/web/` → exit 0. `go test ./internal/web/ -count=1` → ok (real 20s run).

## Functions checked
`avatar_textures.go`: `avatarTextureForPhones`, `shrinkTexture`.
`catalogue_http.go`: `apiLibraries`, `apiBooks`, `apiAuthors`, `apiBookNavigation`, `apiSeries`, `apiBook`, `apiBookSync`, `bookView`, `bookViewWithProgress`, `coverModified`, `library`, `findBook`.

## Finding
No bug found.

## What I verified (and ruled out)
- `avatar_textures.go`: `avatarTextureForPhones` opens + `DecodeConfig` the original, returns it unchanged when small or undecodable, then under a double-checked lock (stat → lock → stat) calls `shrinkTexture`. `shrinkTexture` computes a bounded new size via the aspect-ratio formula (both sides <= 2048), writes to `target.tmp` then `os.Rename` (atomic), closing the output handle on both encode and close error paths and removing the `.tmp` on failure. `config` is only used after the `err != nil` short-circuit, so it is valid when passed to `shrinkTexture`. Existing test `TestABigAvatarTextureIsServedSmallerAndASmallOneIsLeftAlone` asserts the 4096x2048 → 2048x1024 shape and cache reuse; passing.
- `apiBookSync` acquire block: `lib.Store.Acquire` returns `Acquisition{}` (nil Reader) on error, and the type-switch closes the handle in every non-nil case — first branch closes when it reads, else-if closes otherwise. No leak and no nil-deref (the guard `(m.kosync == nil && m.kosyncRemote == nil)` returns NotFound, so at least one is non-nil).
- Cursor/version 409 checks in `apiBooks`/`apiAuthors`/`apiSeries` parse as `(cursor present && !AnchorFound) || version != Version(...)` due to Go `&&`/`||` precedence — this is the intended staleness/gap validation; no operator-precedence bug.
- Next-cursor ItemID matches the request's After* field in each endpoint (`last.Book.ID` ↔ AfterBookID; `last.Name` ↔ AfterID; `last.Representative.ID` ↔ AfterID). Consistent.

## Proposed diff
None.

## Why it is safe
Both files are clean and covered by existing tests; no triggering sequence for a crash, leak, race, off-by-one, or unchecked error could be named.
