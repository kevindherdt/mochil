# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- internal/ingest/sidecar.go  (full, 39 lines)
- internal/isbn/ask.go        (full, 140 lines)
- Supporting context (for callers/tests only, not re-audited): internal/ingest/{executor,filesystem,journal}.go, internal/opf/opf.go, internal/web/managed_ingest_http.go, internal/isbn/{isbn,evidence,extract}.go, plus both *_test.go files.

## Functions checked
- ingest: (`*Executor`)WriteSidecar
- isbn: clip, AskMessage, ParseAnswer, Verify, Choose, (deps) Normalize/Clean, FindIn, result(), chosen-rebuild

## Tool results
- `go vet ./internal/ingest/ ./internal/isbn/` → clean
- `go test ./internal/ingest/ ./internal/isbn/` → ok (passing)
- `go test -race ./internal/ingest/ ./internal/isbn/` → ok (verified)

## Finding
No bug found.

## What I ruled out (with triggering sequences)

### ingest.WriteSidecar
Security path: `safeJournalPath(targetPath)` (rejects empty/>2048/abs/NUL/backslash/unclean `..`) → `.ingest/` prefix rejected → `kindForExtension` must equal Publication → `filepath.EvalSymlinks(e.target(...))` (errors if book missing) → `withinRoot(targetRoot, resolved)` (Rel-based containment, matches the tested pattern) → then under `e.mu` the write goes through `opf.WriteBeside(resolved, ...)` which:
  - `os.Lstat` requires a regular file (no symlink escape — covered by TestASymbolicLinkCannotCarryASidecarOutOfTheManagedLibrary),
  - non-overwrite uses O_CREATE|O_EXCL (no overwrite of a live sidecar — covered by test asserting ErrExists and unchanged content),
  - overwrite writes a `.opf-*` temp in the same dir then atomic `os.Rename` (no half-written sidecar).
Because `resolved` is validated inside the root before the write, the sidecar path (bookPath + ".opf") is inside the root too; the lock is held for the whole write and there is no re-lock/delock (defer, and WriteBeside/Rel/ToSlash take no locks). No race, leak, or off-by-one. The two existing tests exercise parent/absolute/journal/non-book/missing/windows-style/symlink vectors and pass.

### isbn.Verify (the security gate) + ParseAnswer + Choose
- Verify requires Normalize(answer.ISBN) to succeed (valid ISBN-10/13, recomputed 13-digit form) AND the result to equal a candidate OR a number from FindIn(FrontMatter). A model can only pick a number already present in the book; a plausible but unlisted ISBN is refused (TestVerifyAcceptsOnlyNumbersInTheBook: wrong check digit, unlisted ISBN, and decline all rejected). No injection.
- ParseAnswer slices reply[start:end+1] from the first `{` to the last `}` and unmarshals; malformed input → false. Only the isbn/confidence/reason fields are read. null/bool/object isbn → empty ISBN → Verify rejects. Prose without `{` → false. All cases covered by TestParseAnswerReadsJSONAroundWordsAndFences.
- Choose just reorders/annotates already-verified candidates; returns Own=isbn with the helper's reason. No mutation of shared state, no leak.

## Proposed diff
None.

## Why it is safe
Both functions are the security-sensitive paths for their packages (managed-library sidecar write, and the ISBN model-answer gate), they already pass the existing regression tests, `go vet` is clean, and I confirmed the same with `go test -race`. There is no concrete triggering sequence for a race, leak, unchecked error, nil-deref, or off-by-one. "No bug" is the result for this run.
