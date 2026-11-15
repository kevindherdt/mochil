# Boughhunt proposal — internal/readpos (epub.go, text.go)

## Files read
- `internal/readpos/epub.go` (openSpine, readXML, readZip)
- `internal/readpos/text.go` (newChapterText, walk, separate, canonical, squash, squashedIndexOfByte, occurrences, squashedAtFlat, words)

## Functions checked
epub.go: openSpine, readXML, readZip
text.go: newChapterText, walk, separate, canonical, squash, squashedIndexOfByte, occurrences, squashedAtFlat, words

## Finding
No bug found.

### What I verified / ruled out
- **Compile**: `go vet ./internal/readpos/` and `go test ./internal/readpos/` both pass (ok, cached). Earlier a glance suggested an `href`/`href` mismatch, but grep confirmed the variable is consistently `href` (declared on line 65, used on 69/70/72/74) — no undeclared/unused identifier.
- **epub.go openSpine**: `container.Rootfiles[0]` is guarded by the `len(container.Rootfiles) == 0` check at line 39. `hrefs[ref.IDRef]` ok-check returns an error on missing manifest id. `url.PathUnescape` result is only accepted on `err == nil`. File lookup is a `zip.File` map key (no filesystem traversal), so a miss yields a clean error, not a traversal.
- **epub.go readZip**: uncompressed size checked against `limit` before opening; then reads `limit+1` and errors if the slice exceeds `limit`. `defer handle.Close()` — no leak. Both guards are correct.
- **text.go byte/rane maps**: `sqByteAt` is strictly increasing (each appended value is `builder.Len()` before a non-space canonical rune is written, plus a final sentinel = total length), so `sort.SearchInts` in `squashedIndexOfByte` correctly maps a match byte offset (always rune-aligned from `strings.Index`) to its squashed rune index. `sqFlat` is non-decreasing, so `squashedAtFlat` returns the first squashed rune at/after a flat position, matching its doc.
- **text.go separate**: guarded `len(c.flat) == 0` before indexing the last element; `flatNode`/`flatOff` are always appended in lockstep with `flat`, so indices line up — no off-by-one.
- **text.go occurrences**: `from += index + 1` plus continuation-byte skipping keeps `from` on a rune boundary and avoids re-matching; no infinite loop, no out-of-range access.
- **Concurrency/leaks**: `Book` is documented "not safe for concurrent use; create one per operation" and callers build one per op (see book.go). No goroutines, no unclosed handles.

### Triggering sequence (none found)
Every error path returns an error before dereferencing a nil/empty value, and no reachable call passes a slice range that would panic. No concrete runtime bug (race, leak, nil-deref, unchecked error, off-by-one, early lock release) is identifiable.
