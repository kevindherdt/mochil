# Bug hunt — 2026-11-16 (branch `bughunt/2026-11-16`)

Scope: no open findings remained in the proposals (every CONFIRMED finding carries a FIXED
sha), and every non-test file in `internal/document`, `internal/webpub`, `internal/reading`,
`internal/query`, `internal/catalog`, `internal/audio` and `internal/video` is already in
`REVIEWED.txt`. So this run audited unreviewed files in `internal/web` and `cmd/opdshelf`,
and found two defects in one function that both proposals had left open as "lower
confidence": the malformed-wiki-link case in `bughunt-2026-11-13-document-kosync.md`, and a
sibling case in the same scanner that proposal never named.

## Backlink and graph read [[links]] inside code as real mentions

`internal/document/search.go:170-193` (`wikiLinkTargets`) scanned the page's raw Markdown, so
a `[[Home]]` shown as an example inside a fenced block or an inline code span was counted as
a mention. `internal/web/document_http.go:200` serves that list as the page's backlinks and
`internal/web/document_http.go:160` feeds the same targets into `internal/document/graph.go`
(edges), so a note that merely documents the syntax appeared in Home's linked mentions and
drew an edge in the graph. Obsidian does not treat code as links. `internal/document/tags.go`
already skipped fenced and inline code (`pageTags`), so the two readers of the same page
disagreed.

## An unmatched opener swallowed the link after it — the open finding

`internal/document/search.go:170-193`: `oops [[broken then [[Good]]` produced the target
`broken then [[good` instead of `good`, so Good never listed that note
(`bughunt-2026-11-13-document-kosync.md`, "Malformed wiki link swallows later valid link").
The scan now resumes at the inner opener, and a target containing a bracket is not a link,
which is what a renderer does with `[[a [b]]`.

Fix: links are read from the page's prose (`markdownProse` strips fenced blocks and inline
code using the existing `fenceStart`/`fenceRun`) and the scan resynchronises on a nested
opener. Behaviour is unchanged for well-formed links; only text a renderer would not turn
into a link stops being one.

Regression tests `TestBacklinksIgnoreLinksInsideCode` and `TestBacklinksResyncAtNestedOpener`
in `internal/document/backlink_code_test.go`. Red against the previous code:

    backlinks = [Example.md Real.md Sidebar.md], want [Real.md]: only the real link is a mention
    backlinks = [Real.md], want Broken.md and Real.md

Green after: both pass, and the pre-existing backlink tests (`TestBacklinksIncludeMarkdownExtensionNotes`,
`TestVaultBacklinksUseExactWikiTargetsAndRefreshWithTheStore`, graph tests) still pass.

Shipped in `ad8c76f` (web 2026.11.106). Gate: `go build ./...`, `go vet ./...`,
`go test ./...`, `go test -race ./internal/document/`, `check-module-sizes.sh`, `gofmt -l`.
No web asset changed, so the node tests were not run.

## Audited and found clean this run

- `internal/web/koreader_series.go` — neighbour selection is total for fractional and
  duplicate `SeriesIndex` values (ties are skipped, never guessed), NaN is refused, a
  single-volume series returns no neighbours, and the route rejects unescapable ids.
- `internal/web/kosync_remote.go`, `koreader_status.go`, `music_names.go`,
  `library_editor_findings.go`, `koreader_wiki_html.go` (goldmark stays on its default,
  non-HTML-passing renderer), `music_quality_http.go`, `video_quality_http.go`,
  `library_match.go`, `library_editor_collections.go`, `library_editor_quality.go`,
  `library_editor_jobs.go`, `library_editor_isbn.go`, `library_import.go`, `vault_http.go`,
  `library_scan_http.go`, `settings_http.go`, `video_metadata_http.go`,
  `internal/document/graph.go`, `cmd/opdshelf/scan.go`.
- Not fixed, deliberate: a scan request with `all` stops at the first library that cannot be
  scanned while the earlier ones are already queued — a partial result reported as 409, no
  data lost. Changing the reply shape is an API decision, not a defect fix.
