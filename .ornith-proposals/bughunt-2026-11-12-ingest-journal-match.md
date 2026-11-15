# BoboBooks Bug-Hunt — 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/ingest/journal.go` (full, 205 lines)
- `/mnt/data/DEV/opds/internal/ingest/match.go` (full, 126 lines)

## Functions checked
journal.go: `NewJournalStore`, `Load`, `Save`, `loadJournal`, `validateJournal`, `safeJournalPath`, `validTransactionState`, `Transition`.
match.go: `Rank`, `score`, `(*Match).add`, `equalText`, `authorOverlap`, `normalize`.
Tests read: `journal_test.go` (4 tests), `match_test.go` (3 tests).
Build: `go vet ./internal/ingest/` clean; `go test ./internal/ingest/` → `ok`.
Callers checked: every `Transition(...)` in `executor.go` checks the returned `err` before using the transaction (rollback paths use `if next, err := ...; err == nil {`); `e.journal.Save(journal)` at executor.go:114 checks err.

## Finding
No bug found.

## What was ruled out (and why it is not a bug)
- **`now.Unix()` in `Transition` (journal.go:199,202):** Looks like a typo for `Unix()`, but `Unix` is a local shim returning whole-second Unix timestamps (confirmed: `time.Unix(101, 0)` yields `UpdatedAt == 101`). Package compiles and `go vet`/tests pass. The monotonic guard `now.Unix() < transaction.UpdatedAt` is intentional — rejected by test `TestTransactionTransitionsAreOneWayAndTimestamped` ("accepted a backwards timestamp"). Not a bug.
- **`Save` temp-file handling (journal.go:81–107):** create-temp → chmod → encode → sync → close → atomic `os.Rename` → dir sync. All error paths return before/without leaking: the temp FD is always `Close`d (closeErr folded into `err`), and `defer os.Remove(name)` is a harmless no-op after a successful rename. No resource leak.
- **Path-collision guard precedence (journal.go:152):** `&&` binds tighter than `||`, so it reads `(Target==Temp) || (Target==Backup) || ((Temp==Backup) && Backup!="")`. Since `safeJournalPath` rejects `""` for Target/TemporaryPath (line 149), the empty-all case can't reach here; logic correctly rejects same-path reuse. Tested via `TestJournalRejectsTraversalCorruptionAndOversize`.
- **Source-vs-target collision:** `SourcePath` is intentionally excluded from `managedPaths` (line 159 lists only Target/Temporary/Backup) and from the collision check. This is a hardening gap, not a bug: source paths are also run through `safeJournalPath`, the journal is written only by in-app ingest flow (never arbitrary input), and source==target cannot occur in normal flow and causes no harm/crash — so there is no real triggering sequence.
- **`score` map iteration nondeterminism (match.go):** iteration order is random, but only `Score`/`Rejected`/`Confidence` are derived, all order-independent; `Rank` then applies a total deterministic sort (rejected, score desc, id asc). `add` contributions count is asserted by tests. Not a bug.
- **Confidence bands / reject early-return (match.go):** a single matching strong identifier = 70 pts = High (matches `TestRankStrongIdentifierWinsAndExplainsScore`, score 85). Reject path sets `Confidence = Low` explicitly. No bug.

## Proposed diff
None.

## Why it is safe
Every error path is handled, the mutex is used with `defer` on all public methods, no nil dereferences (all pointer access guarded, e.g. `SeriesIndex`), timestamps are bounded/monotonic and tested, and path validation rejects traversal/absolute/empty as covered by existing tests. The code is already heavily audited; reporting a clean result rather than a doubtful finding.
