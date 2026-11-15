# Bug hunt — 2026-11-15

Scope: nightly fix loop, branch `bughunt/2026-11-15`. No open findings remained in the proposal
set: the RTF code-page half of `bughunt-2026-11-13-document-kosync.md` was re-checked and is
already fixed (`internal/document/rtf.go` tracks `\ansicpg` through `rtfState.charset`, and
`TestDecodeRTFCombinesSurrogatePairs`/code-page tests cover it), and every other heading in that
file, `code-review-2026-11-13-round2.md` and `bughunt-2026-11-14-*.md` is marked FIXED.

Two files were then audited line by line (`internal/web/collection_members.go`,
`internal/enrichment/tmdb_portrait.go`) with no defect found, and the audit moved on to the
recent Continue-shelf work. Two confirmed defects, both the same class: the definition of
"being read" that commit `2054233` introduced for the continue shelf was not applied to two
other surfaces that answer the same question.

## 1. OPDS "Continue Reading" lists books nobody is reading — reproduced, FIXED

`internal/web/opds_root.go:53` built the feed from `reading.ListLimit(account, false, 100)`,
which only filters finished and dismissed. It therefore listed a book that had merely been
opened on page one, and books parked as `on_hold` or `dropped` — with their positions printed
as `0% read`, `50% read` and so on. `internal/reading/query.go:86` (`ListContinue`, added in
`2054233`) already encodes the correct rule (unfinished, not dismissed, not parked, `Started()`
i.e. fraction > 0), and both the web shelf (`reading_state.go:153`) and the device shelf
(`koreader_history.go:11`) use it. `internal/reading/status.go:33` even bumps a zero fraction to
`.001` when a book is marked "reading" precisely so it counts as being read, which is the same
rule stated from the other side.

The root navigation had the same problem: `opds_root.go:27` gated the "Continue Reading" entry on
`reading.Has(account, false)`, so the entry appeared with only unstarted or parked books behind
it and led to a shelf that (after the feed fix) lists nothing.

Reproduced through the production path (real handler from `NewMulti`, `GET /opds/continue` and
`GET /opds`, state file written as JSON):

    continue feed lists ">Opened<": ... <title>Opened</title> ... <content type="text">0% read</content>
    root feed offers Continue Reading with nothing in progress: ... <title>Continue Reading</title> ...

Fix: the feed uses `ListContinue(account, "", 100)` and the navigation entry is offered only when
that list is non-empty (`ListContinue(..., 1)`). Regression tests
`TestOPDSContinueReadingSkipsUnreadAndParkedBooks` and
`TestOPDSRootOmitsContinueNavigationWhenNothingIsBeingRead` failed against the previous code and
pass now; the three pre-existing continue-feed tests (bound of 100, account scoping, the 42% read
entry) still pass. FIXED in the commit that carries this file (web 2026.11.99).

## 2. KOReader statistics counted unread and parked books as "in progress" — reproduced, FIXED

`internal/web/koreader_stats.go:42` computed the panel's `in_progress` count from
`ListLibraryLimit(account, false, "", 0)` — every unfinished, non-dismissed position. The panel
("Books in progress: N") sits next to the device's continue shelf, which after `2054233` shows
`ListContinue`, so the two numbers disagreed on the same screen: opening a book at page one, or
parking one as dropped, raised the count without adding anything to the shelf.

Reproduced through `GET /api/koreader/v1/stats` with a device token: four unfinished books (one
being read, one opened at 0%, one dropped at 50%, one on hold at 30%) answered `in progress = 4`
where the shelf showed 1.

Fix: the count comes from `ListContinue`, the same rule both shelves use. `pages_read` is
deliberately unchanged — it still adds up what was read in every unfinished book, parked or not,
because those pages were read. Regression test
`TestKoReaderStatsInProgressAgreesWithTheContinueShelf` failed with `in progress = 4, want 1` and
passes now, and also asserts the count equals the shelf length and that `pages_read` still counts
the parked books' pages (130 of 400).

## Not a bug, checked

- `metadata_http.go:40`, `video_catalogue_http.go:115,220`, `document_http.go:131`,
  `audio_http.go:282` and `library_editor.go:253-256` still build their window as
  `min(offset+limit, total)`, but each clamps `offset` to the list length before that, so
  `offset+limit` cannot overflow the way `bughunt-2026-11-14-paging-overflow.md` described.
- `music_names.go:88` indexes `more[i]` from `ApplyTidy`, and `tidy.go:93` allocates exactly
  `len(tracks)` notes; `ProposeFileNames` likewise returns one proposal per track.
- `collection_members.go`, `collections_change.go`, `editor_undo.go`, `editor_match_cache.go`,
  `library_transfer_steps.go`, `session_store.go`, `static_http.go`, `kosync.go`,
  `koreader_history.go`, `koreader_finished.go`, `video_viewers.go`,
  `video_title_details.go`, `video_episode_details.go`, `koreader_vault_html.go`,
  `tmdb_portrait.go` (web and enrichment), `narration_default.go`, `podcast_summary.go`,
  `library_editor_count.go`, `library_editor_sort.go`, `library_editor_values.go`,
  `music_names_apply.go`: audited, no production-reachable defect found.
