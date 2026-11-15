# BoboBooks overnight bug-hunt (2026-11-12)

## Files read
- `internal/web/collections_response.go`
- `internal/web/collections_state.go`

## Functions checked
- `writeCollectionError(w, r, err)` (collections_response.go)
- `cloneCollectionData(data)` (collections_state.go)

## Finding
No bug found.

## What I checked / ruled out
- `writeCollectionError`: `switch` dispatches on `errors.Is(err, ...)` sentinels
  (`errSmartCollection` -> 409, `errWrongLibrary` -> 400, `os.ErrNotExist` -> 404,
  default -> 500). All sentinels are defined in `collections.go`; the function is
  reachable and correct. `http.NotFound(w, r)` vs `http.Error(w, msg, code)` are
  both valid signatures. No defect.
- `cloneCollectionData`: allocates a fresh Accounts map, a fresh per-account slice,
  and deep-copies the Members backing slice (`append([]collectionMember(nil), ...)`).
  It shallow-copies `Rule *collectionRule` (the pointer is shared, not the rule).
  The Rule pointer is not a leak/race because the snapshot is transient: every
  caller (`collections.go`, `collections_change.go`, `library_editor_collections.go`)
  does `previous := cloneCollectionData(s.data)` then mutates `s.data` then calls
  `persistLocked(previous)`, which only restores via `s.data = previous` when the
  disk save fails. The snapshot is never stored long-term or compared against a
  later state, so sharing the rule pointer across the snapshot boundary is safe.
  `collectionMember` is all string fields, so the value copy is complete.

## Proposed diff
None.

## Why it is safe
No mutation sequence produces observable incorrect behavior; `go vet` is clean and
`go test ./internal/web/` passes.
