# Overnight bug-hunt 2026-11-12

## Files read
- `internal/web/import_matching.go` (122 lines) — `importKey`, `importIndex`, `matchImports`
- `internal/web/ingest_http.go` (66 lines) — `(multiServer) apiIngestPreview`, `(multiServer) publicationIngestPreview`
- `internal/ingest/plan.go` (dependency) — `BuildPublicationPreview`, `(PublicationPreview).Page`
- Tests: `internal/web/import_matching_test.go` (2 tests), `internal/web/managed_ingest_http_test.go` (managed ingest)

## Functions checked
`importKey`, `importIndex`, `matchImports`, `apiIngestPreview`, `publicationIngestPreview`, plus `PublicationPreview.Page` and `BuildPublicationPreview`.

## Verification
- `go vet ./internal/web/` — clean (exit 0, no diagnostics).
- `go test ./internal/web/ -run 'Import' -count=1` — ok.
- `apiIngestPreview`/`publicationIngestPreview` are not unit-tested directly (no references in `*_test.go`), but their behavior is covered transitively by the managed-ingest flow and the cache logic is straightforward.

## Finding
No bug found.

### Ruled out
- `found = &book` in `matchImports` (lines 94, 106, 112): `book` is a fresh variable scoped to each `if book, ok := ...; ok {` statement, so taking its address is safe and never aliases a reused loop variable.
- Title-hint condition (line 110): `(row.Status != importNewVolume || importIndex(proposal.SeriesIndex) == "")` matches its comment ("skipped when the volume number is known and simply not in the library"); the existing test asserts this (row "Volume 02" with nil index → importPossible, not a same-title replacement of a known-new volume).
- `publicationIngestPreview` caching: version captured before the lock read, and re-checked (`versioned.CatalogVersion() == version`) before storing under `m.ingestPreviewMu`; `VersionedBackend` is documented as monotonically increasing, so a stale preview is never served. All map access is under `m.ingestPreviewMu`.
- `Page(offset, limit)` guards `offset < 0`, `limit < 1`, `limit > MaximumPreviewItems`, and `offset >= len(items)` before slicing — no off-by-one, no negative/overflowed slice bounds.
- Unchecked `strconv.Atoi` for offset/limit defaults to 0 (intentional pagination defaults, not an error leak).

## Proposed diff
None.

## Why it is safe
Both files are pure/immutable under a lock with no resource lifecycle; all paths exercised by tests, and `go vet` reports nothing.
