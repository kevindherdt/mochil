# BoboBooks Overnight Bug-Hunt — 2026-11-12

## Files read
- `internal/web/document_cursor.go` (36 lines)
- `internal/web/document_http.go` (276 lines)

## Functions checked
`document_cursor.go`: `encodeDocumentCursor`, `decodeDocumentCursor`.
`document_http.go`: `apiDocuments` (tree branch + no-search cursor branch + search branch), `documentViews`, `apiDocumentText` (tags/graph/properties, backlinks, readtext), `serveDocument`.

Supporting code verified for contracts: `document.Store.Page` (returns `hasMore = end < len(ordered)`; a non-empty `page` is always returned when `hasMore` is true), `document.Store.Items`/`Directories` (defining copies under RLock). `go vet` and `go test ./internal/web/` both pass (exit 0, cached test OK).

## Finding
No bug found.

## What I ruled out (with triggering sequence / verification)
- `encoding/base64` import: resolves (build + vet exit 0); used consistently across ~10 files in `internal/web` including tests. Repo convention, not a bug.
- `page[len(page)-1].ID` (line 96) under `hasMore`: `Page()` returns `hasMore = end < len(ordered)` with `end = min(start+limit, len(ordered))`. `hasMore` true ⟹ `start < len(ordered)` and `limit > 0` ⟹ `len(page) = limit > 0`. No index-out-of-range. Confirmed by the cursor roundtrip test in `document_http_test.go` (first→next page, cross-sort rejection, expiry) which all pass.
- Slicing `filtered[offset:end]` (search branch, lines 127–131): `offset` is clamped to `len(filtered)` when it exceeds it; `end = min(offset+limit, len(filtered))`; both within `[0, len]`, so no panic even when the slice is empty.
- nil-deref / map reads: `documentViews(..., nil)` is passed when there is no search; reading a nil `map[string]string` returns `""`, never panics (line 119 / 142).
- Unchecked errors: the only `_ =` is `json.Marshal` of a plain struct (`documentCursor`), which cannot error. All other `err` values are handled.
- Resource leak: `serveDocument` `defer file.Close()` runs only after a successful `Open`.
- `nosniff` (line 274) and `ETag` header (line 233): match repo-wide convention; `document_http_test.go` expects both.
- Cursor validation (line 84): enforces `cursor.Sort == sortName` and `cursor.ItemID == ""` when a search query is present; cross-sort and search/cursor mixing rejected with 400, as the tests assert.
- `cursor.Version == 0` rejected (line 32): consistent with `Page()` version anchoring; version 0 only occurs pre-scan, before any cursor could be produced.

## Proposed diff
None.

## Why it is safe
No change required — code is correct and fully covered by existing tests. Marking run clean.
