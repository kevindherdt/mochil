# BuboBooks Overnight Bug Hunt — 2026-11-12

## Files read
- `internal/web/hardcover_ignored.go` (156 lines)
- `internal/web/hardcover_links.go` (478 lines)
- `internal/web/multi.go` (field declarations only — read to confirm mutex ownership)

`go vet ./internal/web/` passed cleanly; `go test ./internal/web/` cached ok.

## Functions checked
- `hardcover_ignored.go`: `open`, `has`, `add`, `remove`, `list`, `saveLocked`, `onShelfBefore`,
  `setHardcoverIgnored`, `apiHardcoverIgnore`.
- `hardcover_links.go`: `linkKey`, `openHardcoverLinks`, `get`, `all`, `set`, `saveLocked`,
  `writeJSONFile`, `hardcoverMatches.{open,put,get,list}`, `hardcoverSkipped.{open,add,remove,
  removeLocked,list}`, `saveLocked`, `apiHardcover`, `apiHardcoverLink`, `recordLinkedMatches`,
  `apiHardcoverPreview`, `forgetShelf`.

## Finding
No bug found.

## What I ruled out
- **`writeJSONFile` atomic write (lines 90-113):** `os.CreateTemp` → write → `temp.Close()` → `os.Rename`.
  The temp file is closed before rename; the `defer os.Remove(temp.Name())` only ever runs on an
  already-renamed (nonexistent) name or a failure path, so no leak and no overwrite of `path`.
- **Slice-delete idiom `append(s.items[:i:i], s.items[i+1:]...)`** (used in `remove`, `put`, `removeLocked`):
  the `[:i:i]` zero-cap form forces a fresh allocation, so no backing-array leak and no aliasing.
- **Trailing truncation `s.items[:max]`** in `put`/`open`: bounded by `maximumHardcoverMatches`/
  `maximumSkippedBooks`; harmless.
- **`chosen.Title/Authors/SourceURL` in `apiHardcoverLink` (line 388):** `BookByID` returns a value
  `Suggestion` (see `internal/enrichment/hardcover_status.go:97`), so a zero result cannot nil-deref.
- **Unchecked `writeJSONFile` calls:** all intentional best-effort state saves (documented with `_ =`);
  the one error-returning path in `set` (line 71) rolls back the map entry on failure.
- **Lock ownership:** `hardcoverIgnored`/`hardcoverMatches`/`hardcoverSkipped` are value fields of
  `multiServer` (per `internal/web/multi.go:178-181`), so their embedded mutexes are never copied after
  first use; `hardcoverLinkStore` is a pointer. `hardcoverEnqueue` is nil-checked in `recordLinkedMatches`.
- **Concurrency:** every public method locks; `all()`/`list()` return copies; no lock acquired while
  holding another.
