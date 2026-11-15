# Bug Hunt — 2026-11-12

## Files read
- `internal/podcast/download.go` (full, 365 lines)
- `internal/podcast/duration.go` (full, 24 lines)

## Functions checked
- `DurationSeconds` (duration.go)
- `NewDownloader`, `Path`, `Status`, `Start`, `StartWithError`, `Delete`, `Close`,
  `Jobs`, `Stats`, `RetryFailed`, `Reconcile`, `download`, `downloadProgressWriter.Write`,
  `set`, `fail`, `evict` (download.go)
- Supporting context read for verification: `internal/podcast/store.go` (FeedPolicy validation),
  `internal/jobs/pool.go`, `internal/jobs/progress.go`, and the package tests.

## go vet / go test
- `go vet ./internal/podcast/` → clean (exit 0).
- `go test ./internal/podcast/` → ok, 0.134s (exit 0).
- Installed Go is go1.26.0 (builds fine; go.mod not inspected per task rules).

## Finding
No bug found. Both files are clean.

## What I ruled out (each with a real triggering sequence check)
1. **ErrDuplicate admission return in `StartWithError`** (lines ~101–123): when a retry
   is rejected with `jobs.ErrDuplicate` while a previous failed worker still owns its key,
   `d.state[id]` is restored to `previous` but the *return value* is the generic admission
   failure. This is intentional and explicitly asserted by
   `TestDownloaderRetryWhileFailedJobExitsPreservesFailure` /
   `TestDownloaderCanceledJobRetryReportsAdmissionFailure` (return carries "still stopping",
   stored state carries the real prior failure). Not a bug.
2. **Slice bounds in `Reconcile`** (`episodes[keep:]`, line ~198): `RetainDownloads` is
   validated to [0,50] in `internal/podcast/store.go` (`store.go:291`), and the loop is
   guarded by `if feed.Policy.RetainDownloads > 0`, so `keep` is always in `(0, len]`. No
   out-of-range slice panic possible. Confirmed by `TestDownloaderReconcileRetentionAndStats`.
3. **Oversize boundary checks** (lines 242/246 and 265–269): pre-checks use `>` and the
   copy-based checks use `>` against `min(maxEpisodeBytes, maxBytes)`; a file exactly at the
   limit is accepted (`TestDownloaderAcceptsEpisodeExactlyAtCacheLimit`), a file one byte over
   is rejected (`TestDownloaderRejectsOversizedEpisodeWithoutEvictingExistingCache`,
   `TestDownloaderRejectsUnknownLengthOoversizedEpisodeWithoutEviction`). Correct.
4. **Temp-file leak** after error: `defer os.Remove(name)` (line 257) removes the `.podcast-*`
   temp on every exit path; tests assert no such temp survives
   (`TestDownloaderRejectsUnknownLengthOoversizedEpisodeWithoutEviction`).
5. **Delete-during-final-copy republish** (`download`, lines 279–290): the final rename +
   `evict` is wrapped in `d.mu.Lock()` and checks `d.deleted[episode.ID]` under that lock,
   serializing it with `Delete`. A copy that finishes after delete is treated as canceled and
   never republished. Covered by `TestDownloaderDeleteDuringFinalCopyDoesNotRepublish` and
   `TestDownloaderDeleteThenImmediateRestartKeepsDeletedState`.
6. **Lock ordering / re-lock**: `evict` is called only from `download` while `d.mu` is held and
   does not re-lock; no other method nests locks. `set`/`fail`/`StartWithError`/`Delete` acquire
   and release `d.mu` independently. No deadlock, no lock released too early.
7. **`DurationSeconds` arithmetic** (duration.go): `total = total*60 + number` parses
   `H:M:S` and bare seconds; NaN/Inf/`-Inf`/overflow (`strconv.ParseFloat` returns +Inf for
   huge input) are all guarded and return 0; empty/`:`/`1:` inputs error → 0. Correct.

## Proposed diff
None.

## Why it is safe
No change required. `go vet` is clean and the full `internal/podcast` test suite passes
(`go test ./internal/podcast/`). Every behavior that looks like a bug is an intentional,
tested invariant.
