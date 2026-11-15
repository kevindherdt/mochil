# Bopenhunt proposal: internal/readpos (dom.go, doc.go)

## Files read
- `internal/readpos/doc.go` — package documentation only, no functions.
- `internal/readpos/dom.go` — tolerant XML/HTML element tree parser.
- Context read for verification: `internal/readpos/book.go` (parseChapter caller + callers of the parsed tree) and `internal/readpos/corpus_test.go` / `book_test.go` (existing tests).

## Functions checked
- `parseChapter` (dom.go:35-90) — tolerant streaming parse with CharData merge, EndElement walk-up, error handling.
- `node.isText` (19-20)
- `firstElement` (92-99) — direct-child search.
- `find` (101-111) — recursive subtree search.
- (`book.go:chapter` caller verified: parseChapter errors are propagated, not swallowed.)

## Finding
No bug found.

Ruled out (with reasoning, not dismissed):
- **Nil-deref in CharData merge** (`dom.go:78`): `last := len(current.kids) - 1; last >= 0 && current.kids[last].isText()`. When `current.kids` is empty, `last == -1` so the guard short-circuits before any index access. No path dereferences a nil `*node` — every node is constructed with a non-nil `parent` (root's parent is only ever read if we matched root, which the decoder never emits).
- **Out-of-bounds / nil in EndElement walk-up** (`dom.go:67-71`): loop condition `open != root` guarantees `open.parent` is read only while `open` is a real (non-root) element, so the final `open.parent` that would equal root.parent(nil) is never reached. A mismatched end tag simply leaves `current` unchanged — intentional tolerant degradation, not a crash.
- **Resource leak**: parser uses `bytes.NewReader` (no OS handle); no goroutines, no locks, no channels. Nothing to leak.
- **Off-by-one**: none found in index math.
- **Unchecked error**: the only error-producing call, `htmlindex.Get` (line 41), is checked; `parseChapter` errors are propagated by `book.go`.
- **Offset correctness**: the package doc explicitly documents that offsets may drift a few characters inside a text node — an acknowledged, accepted tolerance, not a bug.

Existing tests (`book_test.go`, `corpus_test.go`) already exercise nested elements, entities (`&nbsp;`, `&eacute;`, `&amp;`), and the anchor round-trip, and pass fresh (`go test -count=1`, 0.008s, ok).

## Proposed diff
None.

## Why it is safe
The parser is bounded, non-recursive-at-deth for realistic EPUBs, and every caller already treats parse failures as hard errors. No new code path was introduced by this review; the package is clean.
