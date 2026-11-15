# Bopenhunt review — 2026-11-12

## Files read
- `internal/web/annotation_http.go` (183 lines, full)
- `internal/web/audiobook_http.go` (75 lines, full)

Supporting files read for verification only:
- `internal/web/audio_title_order.go` (`sortAudioItems`)
- `internal/web/audio_http.go` (`audioArtworkURL`)

## Functions checked
annotation_http.go: `annotationAPI`, `annotationsToNotes`, `exportAnnotations`, `deleteAnnotations`, `serveAnnotations`, `annotationPath`
audiobook_http.go: `audiobookGroupName`, `matchesAudioQuery`, `apiAudiobookSeries`

## Finding
No bug found.

## What was checked / ruled out
- `apiAudiobookSeries`: `items, _ := library.Audio.Snapshot()` discards a `uint64` count (signature is `([]Item, uint64)`, not an error) — intended, not a leak. Grouping by `strings.ToLower(name)` uses `positions[key] = len(groups)` *before* append, so the stored index matches the appended element — no off-by-one. `library` is nil-checked on entry (`library.Audio == nil` → 404). No resource leak or nil deref.
- `annotationAPI` routing order (export, account, notes-suffix, generic) is correct and mutually exclusive.
- `annotationsToNotes`: `book` is nil-checked via `!found` before `book.Title`/`book.Authors`; the `append([]string(nil), book.Authors...)` is a defensive copy. All `Render` error paths handled.
- `exportAnnotations` / `deleteAnnotations` / `serveAnnotations`: method checks, error handling, and the confirmation-string guard are all intact. `_, _ = w.Write(payload)` ignores the write error, which is the existing pattern for file exports (not a new finding).
- `go vet ./internal/web/` reported no issues; `go test ./internal/web/` passes (cached).

## Proposed diff
None.

## Why it is safe
Not changing anything — clean run, both files are already heavily audited.
