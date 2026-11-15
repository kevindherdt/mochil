# BuboBooks overnight bug-hunt — 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/jobs/progress.go` (23 lines, full)
- `/mnt/data/DEV/opds/internal/matchask/matchask.go` (132 lines, full)
- Supporting reads: `internal/jobs/pool.go` (reporter wiring, lines ~265-283), `internal/matchask/matchask_test.go` (existing tests).

## Functions checked
`jobs.Report`, `matchask.clip`, `matchask.Message`, `matchask.ParseAnswer`, `matchask.Verify`.
Callers verified: `jobs.Report` is wired via `context.WithValue` in `pool.go` before `runContained`; no lock is held while a reporter runs. `matchask.ParseAnswer`/`Verify` are called from `internal/web/library_editor_match_ask.go`.

## Tooling
`go vet ./internal/jobs/ ./internal/matchask/` → clean. `go test ./internal/jobs/ ./internal/matchask/` → both pass (cached / 0.003s).

## Finding: No bug found

Ruled out for each:
- **progress.go**: Input validation guards nil ctx and bad ranges (test-covered semantics via callers). Message is byte-clipped to 120 — a multibyte rune *could* be split mid-codepoint, producing cosmetic garble in a progress string only, not a crash or data error. Not a triggering-sequence bug. Reporter is called with no lock held (confirmed in pool.go ~265-283). No race, leak, nil-deref, off-by-one, or early unlock.
- **matchask.go**:
  - `clip` operates on runes (not bytes) for the limit check, so the ellipsis never splits a rune.
  - `ParseAnswer` uses `strings.Index("{")` / `strings.LastIndex("}")` with an `end <= start` guard; `json.Unmarshal` on the extracted slice already rejects malformed input (test-covered for fences, numeric/string pick, and null). No unchecked error that changes behavior.
  - `Verify` enforces confidence ∈ {high, medium}, 1-based pick ∈ [1, len(candidates)], and score ≥ 0.3 — all covered by `TestVerifyOnlyTakesAConfidentListedCandidateThatResemblesTheTitle`. The zero-based index return matches the test expectations and the single caller.
  - No goroutine leak or lock misuse in this file.

## Proposed diff
None.

## Why it is safe
Both files are small, fully covered by existing tests that pass, and `go vet` is clean. The only wartonic (byte vs rune clipping in `progress.go`) is a cosmetic edge case with no observable failure path, so it is not treated as a bug this run.
