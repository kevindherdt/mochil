# Bug hunt: booktext (html.go, sentences.go)

## Files read
- /mnt/data/DEV/opds/internal/narration/booktext/html.go (144 lines)
- /mnt/data/DEV/opds/internal/narration/booktext/sentences.go (133 lines)
- go vet: clean (no output). go test: ok (fresh run passed).

## Functions checked
html.go: `Sentences` (XML streaming parse + sentence reconstruction phase).
sentences.go: `spans` (byte->rune offset mapping + sentence/long-sentence cutting),
`lastIndexRunes`, `leadEnd`; package vars for the sentence-ending regexes.

## Finding
No bug found.

## What I ruled out (with triggering sequence)
1. `byteToRune[m[1]]` key-missing / wrong rune index in `spans`:
   `m[1]` is the byte offset just past a `sentenceEnd` match. That match always ends
   either at `$` (== the final byte offset `at`, which is mapped) or after one-or-more
   `space` runes. Every space rune is a whole UTF-8 rune, so `m[1]` always lands on a
   rune boundary, which is exactly the set of keys the map is built with. No panic, no
   off-by-one. (Go map access would return 0 even if absent, so it could never crash.)

2. Long-sentence split producing a span with `from > to`:
   The loop only runs while `s.to - cursor > maxChars`, so `cursor+maxChars < s.to`,
   and `window := runes[cursor:cursor+maxChars]` is in bounds. In the comma/semicolon
   branch `cutAt <= len(window)-2`, so `end = cursor+cutAt+2 <= cursor+maxChars < s.to`.
   Every emitted `span{cursor, end}` therefore has `end < s.to`, and the trailing
   `span{cursor, s.to}` has `cursor <= s.to`. Parts exactly tile `[s.from, s.to]` with
   no gaps/overlaps (test `TestAVeryLongSentenceIsReadInPartsAtCommas` asserts the parts
   re-join to the original). No `runes[a:b]` with a>b.

3. `leadEnd` out-of-bounds / overlong lead:
   Guard `len(raw) <= leadMin` makes `raw[leadMin:]` safe. Returned value is `index+1`
   where the guard also requires `len(raw)-index > restMin (>=1)`, so `index+1 <= len(raw)`.
   Caller slices `g.text[start:start+cut]` with that, staying in bounds.

4. HTML phase slices (`g.text[start:end]`, `max(0,start-context)`, `min(len(g.text),end+context)`,
   `g.text[start:start+cut]`): all indices are rune positions already constrained to
   `[0, len(g.text)]`; `len` counts runes, consistent with the rune-based indices. No OOB.

5. No resource leak: `Sentences` consumes a reader that is always wrapped by
   `ChapterSentences` as `io.LimitReader(handle, 8<<20)` (a limited *Reader, not a Closer);
   the decoder has no Close to leak. Truncated readers are intentionally treated as
   "read as far as it goes" (`TestAChapterThatStopsEarlyIsReadAsFarAsItGoes`).

## Proposed diff
None — code is clean.

## Why it is safe
Every index math is rune-consistent, map lookups are boundary-safe, slice bounds never
invert, and the existing test suite (`TestAChapterIsReadInOrderWithInlineMarkup`,
`TestSentencesKnowWhereTheyAre`, `TestAVeryLongSentenceIsReadInPartsAtCommas`, etc.)
covers the paths most likely to hide these classes of bug.
