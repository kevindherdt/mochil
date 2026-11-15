# Bug hunt — 2026-11-14

Scope: nightly fix loop, branch `bughunt/2026-11-14`. No open findings remained in the
proposal set (every entry in `bughunt-2026-11-13-document-kosync.md` and
`code-review-2026-11-13-round2.md` is marked FIXED and was re-checked against the current
code), so two unreviewed files were audited line by line: `internal/webpub/overlay.go`
(with `webpub.go`, `pages.go`, `textonly.go` around it) and `internal/document/graph.go`
(with `item.go`, `properties.go`, `docx.go`, `text.go`, `store.go`).

## 1. Media overlay drops narration for encoded `#` in a file name — reproduced, FIXED

`internal/webpub/overlay.go:86-94` (`resolveIn`) unescaped the href and then truncated it at
`#`. A chapter or narration file whose name contains a literal `#` is percent-encoded in the
package document and in the SMIL, so `track%232.mp3` became `track#2.mp3` and was then cut to
`track`; `files[par.audio]` was nil, every clip in that chapter was skipped, and the chapter
vanished from `/overlay.json`. The chapter href had the same fate (`text/chapter%231.xhtml`
became `text/chapter`), so it would no longer have matched the reading order `Build` produces
— `Build` already split the fragment before unescaping (4db fix in `e9b1a78`), so the two
disagreed.

Reproduced through the production path (`BuildOverlay`, the function behind
`internal/web/readium_http.go:176`'s `overlay.json` and `internal/web/android_devices.go:486`):

    chapters = [], want the narrated chapter

Fix: `resolveIn` splits the fragment before unescaping, and `Build`'s private resolver now
delegates to it, so the manifest, the overlay and `WriteTextOnly` cannot drift apart again.
Regression test `TestOverlayResolvesEncodedHashesInChapterAndAudioNames` also asserts the
overlay chapter href equals `Build`'s reading-order href. FIXED in the commit that carries
this file (web 2026.11.91).

## 2. `.markdown` notes are absent from the link graph — reproduced, FIXED

`internal/document/graph.go:49` kept a page only when `item.Format == "md"`. `Format` comes
from the extension (`item.go:83`), so a note saved as `.markdown` is `"markdown"`: it is
indexed, searchable, tag-indexed and listed in backlinks (`store.go:87,112,318,392` all use
`markdownFormat`), but it was never a graph node and its `[[links]]` produced no edges. This
is the same defect class as the tag-index filter fixed in `7dd1cb4`; that fix introduced
`markdownFormat()` and swept `store.go`, but not `graph.go`.

Reproduced with a vault holding `Home.md` and `Longform.markdown` ("See [[Home]]."):

    nodes = [Home.md], want the .markdown note as a page too

Fix: `markdownFormat(item.Format)`. Regression test
`TestGraphIncludesMarkdownExtensionNotes` asserts both the node and the edge.

## Not changed (deliberate)

- `internal/web/vault_http.go:59,67,75`, `internal/web/document_http.go:196,227,240` and
  `internal/document/text.go:68` gate vault editing (and the exact-bytes read that the
  writer's revision check depends on) on the bare `"md"` format. Making `.markdown` notes
  editable in the Wiki editor is a product decision, not a repair: the current behaviour is
  self-consistent (read-only, no edit revision), so it is reported rather than changed.
- `internal/document/store.go:240` returns `relErr` from the walk callback, which would abort
  the walk — the same class as the `lstat` fix, but `filepath.Rel` between two absolute paths
  under the same root cannot fail in practice. Left alone, noted here for completeness.

Verification status per finding: both `reproduced` (real RED output above, through the
production functions), then fixed and GREEN.
