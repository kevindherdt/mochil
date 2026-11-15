# Bug hunt — 2026-11-14 (second run)

Scope: nightly fix loop, branch `bughunt/2026-11-14-2`. Every finding in
`bughunt-2026-11-13-document-kosync.md`, `code-review-2026-11-13-round2.md` and the
earlier `bughunt-2026-11-14-webpub-overlay-graph.md` is marked FIXED and was re-checked
against the current source, so two unreviewed files were audited line by line:
`internal/web/koreader_browse.go` (with `koreader_home.go`, `koreader_plugin.go`
around it) and `internal/web/video_metadata_match_http.go`.

## 1. A KOReader collections page with an offset past the end panics — reproduced, FIXED

`internal/web/koreader_browse.go:182` sliced with raw request arithmetic:

    out.Groups = out.Groups[min(offset, len(out.Groups)):min(offset+limit, len(out.Groups))]

`offset` is parsed straight from the query (`koReaderPage`, line 109-111) and is accepted up
to `MaxInt`. `offset+limit` then overflows to a negative number, `min` returns it, and the
slice expression panics: the start is clamped to the end of the list but the end is negative.
The same file already carries `koReaderPageBounds` (line 117) with a comment saying exactly
this ("adding the limit before clamping can overflow") — the collections branch just did not
use it.

Reproduced through the production path (`koReaderPlugin` → `serveKoReaderBrowse` →
`koReaderBrowseView`, the handler behind `/api/koreader/v1/browse`):

    GET /api/koreader/v1/browse?kind=collections&offset=9223372036854775807&limit=100
    panic: runtime error: slice bounds out of range
    ... internal/web/koreader_browse.go:182

Fix: the branch uses `koReaderPageBounds`. Regression test
`TestKoReaderCollectionBrowseClampsHugeOffset` asserts total 1 with no groups.

## 2. The TMDB matching run has the same overflow — reproduced, FIXED

`internal/web/video_metadata_match_http.go:55,59` (`apiVideoMetadataMatch`, reached from
`/api/video-metadata-match/<library>` via `router.go:82`):

    end := min(len(targets), offset+maximumMatchesPerRequest)
    for _, target := range targets[min(offset, len(targets)):end] {

`offset` is only lower-clamped (line 51), so a large value overflows `offset+40` negative and
`targets[start:end]` panics before any TMDB request is made — an empty library panics too,
because `min(0, negative)` is still negative.

    POST /api/video-metadata-match/movies?offset=9223372036854775807
    panic: runtime error: slice bounds out of range
    ... internal/web/video_metadata_match_http.go:59

Fix: `start, end := pageWindow(offset, maximumMatchesPerRequest, len(targets))`, loop over
`targets[start:end]`. Regression test `TestVideoMetadataMatchClampsHugeOffset` asserts a 200
with `unmatched_total:1` and no `next_offset`.

## Shared helper

`internal/web/page_window.go` adds `pageWindow(offset, limit, total) (start, end)` with the
overflow-free arithmetic (`end = start + min(limit, total-start)`), and
`koReaderPageBounds` now delegates to it, so the paging rule has one implementation. The
other paging handlers in `internal/web` (document, metadata, video catalogue, audio, android)
clamp `offset` to the list length *before* adding the limit, which keeps them safe; they were
left alone rather than converted in a defect fix.

## Verification status

Both `reproduced` — the RED output above is the real panic through the production route, not a
helper probe — then fixed and GREEN. Gate: `go build ./...`, `go vet ./...`,
`go test ./...`, `go test -race ./internal/web/...`, `check-module-sizes.sh`, `gofmt -l` on the
touched files. No web asset changed, so the frontend suite was not run.
