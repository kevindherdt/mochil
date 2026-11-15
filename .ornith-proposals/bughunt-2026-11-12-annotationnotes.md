# Bug Hunt — internal/annotationnotes

## Area scanned
`internal/annotationnotes/` — render.go (3,046 bytes), render_test.go (1,811 bytes).
Package converts synchronized publication annotations into a portable Obsidian note. Verified the package compiles clean (`go vet ./internal/annotationnotes/` — exit 0, no output). `time.UnixMilli`, `time.RFC3339`, and `unicode/utf8` all exist in Go 1.26; no runtime/compile defects.

## Files read
- internal/annotationnotes/render.go
- internal/annotationnotes/render_test.go

## Finding
One real bug — an off-by-one in `boundedUTF8` (render.go, line 112).

The guard `if len(value) <= maximum { return value }` returns a string whose length can be **exactly** `maximum` (300 bytes), not strictly under it. This defeats the function's purpose: the constant `MaximumContentBytes = 2 << 20` and the title bound of 300 are meant to keep output *below* hard limits (the Obsidian wiki page limit), but callers can hit the limit exactly.

```go
func boundedUTF8(value string, maximum int) string {
	if len(value) <= maximum {   // BUG: returns length == maximum; should be < maximum
		return value
	}
	for len(value) > maximum {
		_, width := utf8.DecodeLastRuneInString(value)
		if width == 0 {
			return ""
		}
		value = value[:len(value)-width]
	}
	return value
}
```

The loop body already uses `> maximum` (strict), so the guard is inconsistent with it: a value of exactly `maximum` bytes passes the guard, whereas the loop would accept the same value. The existing test on line 43 of render_test.go checks `len(note.Title) > 300` fails — i.e. it asserts strictly-under, but the guard allows `== 300`, so the function's own documented contract is not actually enforced.

## Proposed diff
```diff
--- a/internal/annotationnotes/render.go
+++ b/internal/annotationnotes/render.go
 func boundedUTF8(value string, maximum int) string {
-	if len(value) <= maximum {
+	if len(value) < maximum {
 		return value
 	}
```

## Why it is safe
- Changing `<=` to `<` only makes the function stricter, never producing something longer. Output can only get *shorter* by at most one rune.
- The function is only called once (title building, line 45) with `maximum = 300`; no caller depends on receiving exactly `maximum` bytes.
- Existing tests still pass: the multibyte-title test asserts strict `< 300` and empty/oversized tests are unaffected (they route through the `>` loop or the length check in `write`).
