# Bug-hunt run 2026-11-12 — booktext

## Files read
- `internal/narration/booktext/book.go` (54 lines)
- `internal/narration/booktext/clean.go` (32 lines)
- `internal/narration/booktext/booktext_test.go` (171 lines, existing tests)
- Callers in `internal/web/narration_book.go` (`narrationChapters`, `narrationSentences`)
- `webpub.Open` signature in `internal/webpub/webpub.go`: `(io.ReadCloser, int64, bool)`

## Functions checked
`book.go`: `Chapters`, `ChapterSentences`.
`clean.go`: the `noise` regex slice, `WorthReading`, `matterTitle`, `IsMatterTitle`.

## Finding
No bug found. `go vet` is clean and `go test ./internal/narration/booktext/` passes.

## What I ruled out
- **`ChapterSentences` ignored second return of `webpub.Open`**: returns the
  uncompressed size as a value nobody needs; intentionally discarded (`_`). The
  handle is `defer`red and closed, so no leak. No triggering sequence.
- **`io.LimitReader(handle, 8<<20)`**: `8<<20` = 8 MiB, correct precedence. Graceful.
- **`Chapters` TOC fragment stripping**: the strip (splitting at `#`) is applied to
  TOC-derived title-map keys but ReadingOrder keys are looked up raw. ReadingOrder
  hrefs are built in `webpub.go` via `resolve(item.Href)` and virtual-href splitting
  — none carry a fragment — so keys always match. Even in the (non-occurring)
  mismatch case, the only effect is an empty `Title` string, never a crash. Not a bug.
- **`noise` regexes / ReDoS**: Go uses RE2 (linear-time NFA simulation), no
  catastrophic backtracking, so these are safe regardless of input.
- **`IsMatterTitle`**: title is field-collapsed then anchored `^(?:...)\s*$`; the
  `s?` possessive and the `index`/`source isbn` branches are covered by the
  existing `TestMatterTitles` / `TestStoryTextThatLooksLikeBoilerplateIsKept` tests,
  both passing.
- **`ChapterSentences` input**: malformed markup is handled by `Sentences` (outside
  these two files), which the existing `TestAChapterThatStopsEarlyIsReadAsFarAsItGoes`
  already exercises.

## Proposed diff
None.

## Why it is safe
All behavior is exercised by passing tests; vet clean; no unchecked resource,
no panic path, and every suspicious spot has a concrete non-triggering or
graceful outcome.
