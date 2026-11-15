# BoboBooks Bug-Hunt — 2026-11-11

**Mode chosen: MODE B (no concrete bug found).**

## Why Mode B

I read the actual source across all three scoped packages and found nothing
concretely wrong — no race, leak, off-by-one, nil-deref, or unchecked error
that matters. Every path I traced was carefully guarded and consistent with the
active maintenance in progress. Rather than invent a bug, Mode B applies: one
small, genuinely useful unit test locking in an edge case that currently has
zero coverage.

## What I read (evidence)

- `internal/audio/progress.go` — `Put`/`PutIfRevision`: monotonic guard
  (`p.Position + 0.25 < current.Position`), un-finish guard (`current.Finished
  && !p.Finished`), and the auto-complete threshold
  `p.Position/p.Duration >= .98` -> `p.Finished = true`.
- `internal/audio/progress_validation.go` (0.98 auto-complete logic).
- `internal/audio/progress_checkpoint_retry_test.go`,
  `progress_status_retry_test.go`, `progress_persistence_test.go`,
  `progress_concurrency_test.go` — coverage of idempotent checkpoints, stale
  acknowledgements (equivalent within 0.25s tolerance), and 100-way concurrent
  checkpoints.
- `internal/audio/state_io.go`, `analysis_queue.go`, `analysis.go` (ApplyAnalysis).
- `internal/video/progress.go`, `acquisition.go`, `item.go`, `subtitle.go`.
- `internal/web/catalogue_http.go` (pagination — all `len-1` accesses guarded by
  `len(...) > 0`), `hermes_library.go` (text-based levenshte `editDistance` —
  textbook DP, correct).

No concrete runtime bug surfaced.

## The untested edge (chosen Mode B addition)

The passive-checkpoint auto-complete threshold is user-visible (a checkpoint at
or above 98% completes playback so "continue watching" drops the item). It has
**zero** test coverage. The boundary is deliberately tight: 588/600 == 0.98
exactly completes, while 587/600 == 0.9783 does not.

Motivating code — `internal/audio/progress.go` `Put`:

```go
p, err := s.put(...)          // validated
p.Duration = ...
if p.Duration > 0 && p.Position/p.Duration >= .98 { // auto-complete
    p.Finished = true
}
```

The existing tests never construct a checkpoint in the 90–98% completion band,
so this branch is unexercised. (The only "0.98" hit anywhere is
`internal/audio/probe_test.go`, an unrelated peak-parsing value.)

## Tests run (real output)

New file: `internal/audio/progress_finish_test.go`, two tests:

```
$ go test ./internal/audio/ -run 'TestPassiveCheckpoint.*' -v
=== RUN   TestPassiveCheckpointAt98PercentAutoCompletes
--- PASS: TestPassiveCheckpointAt98PercentAutoCompletes (0.00s)
=== RUN   TestPassiveCheckpointJustBelow98PercentStaysFinishedFalse
--- PASS: TestPassiveCheckpointJustBelow98PercentStaysFinishedFalse (0.00s)
PASS
ok 	opdshelf/internal/audio	0.002s
```

Proved NEW — with the file temporarily removed the same selector matches
nothing:

```
$ go test ./internal/audio/ -run 'TestPassiveCheckpoint.*' -v
testing: warning: no tests to run
ok 	opdshelf/internal/audio	0.002s [no tests to run]
```

Regression (whole package, race detector clean):

```
$ go test -race ./internal/audio/
ok 	opdshelf/internal/audio	1.915s
```

`go vet ./internal/audio/` -> `VET_EXIT=0`.
`go build ./internal/web/... ./internal/video/... ./internal/audio/...` -> `BUILD_EXIT=0`.

## Status

- **Not committed, not pushed.** Change is an uncommitted working-tree diff
  (staged as a single explicit file, no `git add -A`).
- The diff is below.
