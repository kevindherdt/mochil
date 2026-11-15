# Bug Hunt — internal/catalog (pages.go, preferred_formats.go)

## Files read
- internal/catalog/pages.go (105 lines, top to bottom)
- internal/catalog/preferred_formats.go (85 lines, top to bottom)
- internal/catalog/publication_groups.go (context: publicationPartitions)
- internal/catalog/catalog.go (Page struct + interfaces)
- internal/catalog/cbz_test.go, preferred_formats_test.go (existing tests)
- go vet ./internal/catalog/ -> clean; go test ./internal/catalog/ -> ok (cached, passing)

## Functions checked
pages.go:    zipPageReader.Read, zipPageReader.Close, Store.Page, naturalLess
preferred_formats.go: PreferFormats, PreferredBackend.Scan, PreferredBackend.Books,
                     PreferredBackend.rank, PreferredBackend.CatalogVersion,
                     PreferredBackend.MetadataHydrating

## Finding
No bug found.

## What I verified (and ruled out)
- Store.Page: On every early-return error path (index out of range, oversize, entry.Open
  failure) it calls zr.Close() only AFTER the zip.OpenReader success check at line 38/39,
  so zr is guaranteed non-nil there. On error BEFORE that check it returns Page{}, err;
  Go's archive/zip.OpenReader returns a nil reader on failure, so there is no leak.
- On the success path, zr is intentionally handed to the caller via zipPageReader (its
  Close closes both the page reader and the zip), matching the caller contract exercised
  in cbz_test.go (defer page.Reader.Close()). No leak introduced by Page itself.
- naturalLess: verified antisymmetric/consistent for digit runs incl. leading zeros and
  the "01" vs "1" edge case used by the natural page-order test (page1, page2, page10);
  sort.SliceStable is used so no panic risk from ordering. Order is deterministic.
- preferred_formats.go Books(): best[key] is always populated in the first pass for every
  non-empty partition key, so the second-pass lookup best[key] can never return the
  zero-value 0 and falsely match rank 0. Books with key=="" (ambiguous/unknown editions)
  are intentionally kept (not collapsed). Same-format equivalents and conflicting
  languages/identifiers/roles are preserved (all covered by preferred_formats_test.go).
- rank(): unknown formats return len(formats)+1, always higher than any real rank, so
  preferred formats sort first — correct.
- Scan(): overwrites stats.Books with len(Books()); this is the intended filtered-snapshot
  semantics for PreferredBackend, not a defect.

## Triggering sequence
None — no concrete race, leak, unchecked error, nil-deref, or off-by-one is reachable.
All callers (internal/web/{web,android_devices,koreader_browse}.go) pass r.Context(),
book, index and drive page.Reader; behavior is unchanged.

## Proposed diff
None.

## Why it is safe
Code is heavily audited; vet clean, tests pass, every function verified against a concrete
trigger with no reachable failure path.
