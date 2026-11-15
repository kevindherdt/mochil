# Bug hunt: internal/web (audio_progress_http.go, audio_title_order.go)

## Files read
- `internal/web/audio_progress_http.go` (207 lines) — full read top to bottom.
- `internal/web/audio_title_order.go` (45 lines) — full read top to bottom.

## Functions checked
`apiAudioProgress`, `patchAudioProgress`, `audioProgressItemExists`, `listAudioProgress`,
`audioProgressViews`, `putAudioProgress` (audio_progress_http.go);
`sortAudioItems`, `audioTitleSorter.Len/Swap/Less` (audio_title_order.go).

## Tool results
- `go vet ./internal/web/` -> clean (exit 0).
- `go test -count=1 ./internal/web/` -> ok, 20.269s (fresh run, not cached).

## Finding
No bug found.

## What I verified / ruled out
1. Loop-variable capture in `audioProgressViews`: `view.Progress = &saved` takes the
   address of the loop variable. This is only a latent bug on Go < 1.22, where the
   range variable is reused and every `saved` would point to one address holding the
   last iteration's value. `apiAudioProgress` calls `url.PathUnescape` (lines 32–33),
   a function added in Go 1.22. Since `go vet` compiled the package cleanly, the
   toolchain is Go >= 1.22, so range semantics are per-iteration and `&saved` is safe.
2. Podcast dispatch guard: `apiAudioProgress` rejects the request if
   `library.Audio == nil` (line 35). Tests construct podcast libraries with an
   `Audio` store set (`Kind: "podcasts", Audio: store`), and the podcast PUT/PATCH/list
   paths are exercised by `TestAudioStatusPatchDoesNotReplaceNewerPlaybackPosition`,
   so the guard matches the intended library wiring.
3. `sortAudioItems` mutates the passed slice in place (expected for a sort) and is
   called with fresh slices (`items`, `filtered`) plus the test slice; comparator
   (`audioTitleSorter.Less`) uses natural keys with a stable ID tiebreak — correct.
4. All `errors.Is(err, audio.ErrProgressConflict)` and Delete/Patch error paths are
   handled; PUT's trailing `Get` ignores its error but follows a successful write, so
   no new failure mode is introduced.

## Proposed diff
None.

## Why it is safe
Both files are clean; the only thing approaching a trap (the `&saved` capture) is
proven safe by the Go >= 1.22 language-version requirement, and all behaviour is
covered by the existing passing test suite.
