# Bug hunt: 2026-11-12 (internal/web)

## Files read
- internal/web/hardcover_progress.go
- internal/web/hardcover_rating.go

## Functions checked
- hardcover_progress.go: hardcoverTimings, progressDue, sendProgressToHardcover
- hardcover_rating.go: ratedBooks, sendRatingsToHardcover, sendRatingToHardcover

## go vet / go test
- `go vet ./internal/web/`: clean (no output)
- `go test ./internal/web/`: ok (re-run with -count=1 confirms current code passes)

## Finding
No bug found.

## What I ruled out (each verified against callers + tests)
- Context leaks: both sendProgressToHardcover and sendRatingToHardcover build `context.WithTimeout` and
  `defer cancel()` before every call path; no early return skips cancel.
- Missing error / nil-deref: both functions guard hardcoverAccount + hardcoverIgnored up front, and resolve
  the HardcoverID via hardcoverLink then hardcoverMatches with explicit `!ok / !found / == ""` checks before use.
- progressDue logic: verified against TestProgressIsSentFirstThenOnlyAfterTimeAndMovement — seen=false always
  sends once; otherwise requires both `now.Sub(previous.at) >= progressEvery` (2m) and `|fraction-previous| >= 0.01`.
- rating->stars conversion: `float64(book.Rating) / 2`. Looks suspicious in isolation, but TestRatingABookInTheEditorReachesItsHardcoverShelfEntry
  asserts a 4.5 rating reaches Hardcover as `"rating":4.5` in the request body and that test passes on current
  code, so the store rating scale and the /2 are consistent by design (not a bug).
- ratedBooks dedupe + selection: verified against TestRatedBooksNamesEveryBookWhoseRatingAnEditTouched (a, c, e).
- Module gating: sendRatingsToHardcover returns early on len(ids)==0, nil enqueue, or module off; tested.

## Proposed diff
None.

## Why it is safe
No change is proposed. Both files are guarded, resource-safe, and covered by passing tests in internal/web
(hardcover_progress_test.go and hardcover_rating_test.go).
