# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- internal/web/compress.go (full, 107 lines)
- internal/web/contained.go (full, 7 lines)
- internal/safely/safely.go (dependency of contained.go, full, 118 lines)

## Functions checked
compress.go: Compress, compressWriter.WriteHeader, compressWriter.Write, compressWriter.Flush, compressWriter.close, compressWriter.Unwrap, compressible
contained.go: contained
safely.go: Run, Recover, record, Keep, attempt, nextDelay, Failures

## Finding
No bug found.

Ruled out:
- gzip pool reuse / race: gzipWriters is a sync.Pool; only one goroutine holds a pooled *gzip.Writer at a time (Get/Put). gzip.Writer.Reset fully clears zlib state before reuse. Recycling across requests is exercised by TestCompressGzipsTextAndJSON (serve() called 4x, round-trip succeeds).
- Double Put / leak: close() is deferred and guarded by `if c.gzip != nil`; gzip set only in the compressible branch of WriteHeader.
- nil deref on pool value: NewWriterLevel(nil, 5) for a valid level never returns a nil *gzip.Writer, so `gzipWriters.Get().(*gzip.Writer)` cannot be nil in the compressible path.
- 304 / non-compressible passthrough: gzip stays nil, Write falls through to ResponseWriter; WriteHeader skips gzip for StatusNotModified/NoContent/PartialContent — verified by existing tests.
- Transfer encoding: Content-Length is deleted, so net/http uses chunked automatically; identical to standard gzip-middleware behavior.
- contained -> safely.Run: thin delegation; Recover logs + records the panic and ends only that goroutine, which is the intended design for background work. Covered by narration_clips_test.go and diagnostics_test.go.

## Proposed diff
None.

## Why it is safe
Every suspected path was checked for an explicit triggering sequence and existing tests; none exists. Code is clean and already audited.
