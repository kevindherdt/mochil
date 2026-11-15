# BoboBooks Overnight Bug-Hunt — internal/catalog

- **Date:** 2026-11-12
- **Files read:** `internal/catalog/epub_metadata.go` (268 lines, all), `internal/catalog/inference.go` (131 lines, all)
- **Commands:** `go vet ./internal/catalog/` → clean; `go test -count=1 ./internal/catalog/` → `ok` (0.062s)
- **Verifiers consulted:** `extra_metadata_test.go`, `inference_test.go`, `opf_roundtrip_test.go`

## Functions checked
**epub_metadata.go:** `epubReadAlong`, `epubCreators`, `readEPUB`, `firstIdentifier`, `withExtraMetadata`, `epubSeries`, `zipFile`, `decodeZipXML`, `first`, `clean`, `truncate`, `parseSeriesIndex`.
**inference.go:** `inferFilesystemMetadata`, `inferMarkedSeriesIndex`, `markedSeriesIndex`, `parseNumberedFilename`, `displayFilename`, `inferFilenameAuthor`, plus the four package-level regexps.

## Finding
No bug found.

## What I ruled out (per function)
- **Resource leaks:** `readEPUB` defers `zr.Close()`; `decodeZipXML` defers `reader.Close()` after checking `err`. `decodeZipXML` wraps the reader in `io.LimitReader(reader, 8<<20)` so a malformed 10 GB stub can't blow memory. No leaked handles.
- **Unchecked errors:** `readEPUB` propagates every error from `zip.OpenReader`, `decodeZipXML`; `containerRootfiles[0]` is guarded by the `len(container.Rootfiles) == 0` check on the previous line; `container.Rootfiles[0].FullPath` is used only after `zipFile(...)` non-nil check. All error paths in both files are handled.
- **Nil deref:** `epubCreators`/`epubSeries`/`withExtraMetadata` operate on value `packageXML`; maps lookups return zero-value `*collection`/strings, never panics. `markedSeriesIndex` bounds-checks `matches` to `== 2`. No deref of un-sourced pointers.
- **Off-by-one / slice bounds:** `inferFilenameAuthor` uses `separator := strings.LastIndex(value, " - ")` then guards `separator+3 >= len(value)` before `value[separator+3:]` — safe. `truncate` indexes `[]rune(value)[:limit]` only after `len(runes) <= limit` check — safe.
- **Locks / concurrency:** neither file touches sync primitives; `inferFilesystemMetadata` mutates a slice in place via `&books[i]`, which is correct for a value slice.
- **Regexp:** `(?i)` case-insensitive inline flag compiles and the inference tests pass on current source.

## Proposed diff
None.

## Why it is safe
All callers and the existing tests pass; every error path is checked, all reads are bounds/nil-guarded, and no leak or race exists in either file.
