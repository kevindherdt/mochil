# Bug-hunt: internal/metadata (jobs.go, inspection.go)

## Files read
- /mnt/data/DEV/opds/internal/metadata/jobs.go (427 lines)
- /mnt/data/DEV/opds/internal/metadata/inspection.go (172 lines)

## Functions checked
inspection.go: Inspect, editionKey, specialPublication, duplicateVolumeIsIntentional, normalizedEditionTitle, Report.add, allBlank, allUnknown.
jobs.go: OpenJobStore, Create, inheritDecisionsLocked, List, Get, Decide, DecideMany, MarkApplied, jobStatus, cloneJob, saveLocked, propose, normalizedSeries, consistentSeriesAuthors, titleVolumeNumber, titleVolumeProposal, newJobID.

## Tooling
- `go vet ./internal/metadata/` -> exit 0, no output (clean).
- `go test ./internal/metadata/` -> `ok  opdshelf/internal/metadata  (cached)` (exit 0). Package compiles; the package-level `regexp.MustCompile` values compile and init at test load with no panic, confirming the regexps (incl. the `(?i)` inline flags) are valid.

## Finding: No bug found

## Verification of things that could have been a bug (ruled out)
- **Import `encoding/hex`**: looks non-obvious but vet/test both pass, so it is a real, valid stdlib package (`hex.EncodeToString` used at newJobID line 424). Not a bug.
- **Concurrency / lock discipline**: List and Get take RLock; Create, DecideMany, MarkApplied take the write Lock. `saveLocked` only ever runs while the write lock is held, and it does blocking file I/O under it by design (serializes saves, no corruption). Create uses manual Lock/Unlock with no early return between them; no lock released too early.
- **Resource leak in saveLocked**: temp file is created, chmod 0600, Write, Sync, Close, then atomic Rename. `defer os.Remove(temporaryName)` cleans up on every pre-rename error path; on success the temp is already renamed so Remove is a no-op. No leaked temp files.
- **Rollback on failure**: Create restores `previous` on save error; DecideMany/MarkApplied restore `original`/status on save error. All error paths handled; no partial-commit corruption.
- **nil deref**: `book.SeriesIndex` (a *float64) is deref'd only after a `!= nil` guard (Inspect lines 53/58). `duplicateVolumeIsIntentional` deref's `books[0]` but callers guarantee `len(orderCandidates) >= 2` (guard at line 80).
- **off-by-one**: `s.jobs[:50]` keeps the newest 50 after prepending; `decisions > 500` rejected; no index-based loop runs out of bounds.

## Why it is safe
Both files are pure (inspection.go has no I/O/concurrency; jobs.go is fully lock-guarded and writes are atomic). Every checked error path is handled, every possible nil deref is guarded, and vet + tests are green. No concrete triggering sequence for a race, leak, unchecked error, nil deref, or off-by-one could be named — so this is reported clean rather than with a doubtful finding.
