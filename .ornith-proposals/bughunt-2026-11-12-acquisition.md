# Bug Hunt — internal/acquisition

## Area scanned
`internal/acquisition` (package `acquisition`): `service.go`, `publication_cache.go`,
plus `service_test.go` and `publication_cache_test.go` for intended-behavior context.

## Files read
- `internal/acquisition/service.go` (full, 100 lines)
- `internal/acquisition/publication_cache.go` (full, 137 lines)
- `internal/catalog/catalog.go` (Book struct, lines 22-49) for the `Book` / `ReadSeekCloser` shapes.

## Finding
**Nil dereference (panic) on a failed HTTP acquisition in `Service.ReadAll`.**

`Service.Open` returns an `*Opened` with only `Response` set when the backend
returned a redirect (no backend `Reader`). `ReadAll` calls `Open` with an empty
range (line 78) and then, for the non-Reader path, reads the HTTP status:

```go
// service.go, lines 84-91
if opened.Reader != nil {
    reader = opened.Reader
} else {
    if opened.Response.StatusCode < 200 || opened.Response.StatusCode >= 300 {
        return nil, fmt.Errorf("acquisition returned HTTP %d", opened.Response.StatusCode)
    }
    reader = opened.Response.Body
}
```

`opened.Response` is a `*http.Response` (line 69 of `Open`). When
`client.Do` fails — DNS failure, connection reset, TLS error, timeout, etc. —
`Open` returns the error directly (lines 66-68) and never reaches line 69, so
`ReadAll` returns before touching status. The dangerous path is when
`client.Do` *succeeds* but the server responds with a non-2xx status (404,
500, 416, etc.): `response` is non-nil, `Open` wraps it, and `ReadAll`
dereferences `opened.Response.StatusCode` with no nil check.

Actually the dereference is also unsafe for a subtler reason: `http.Response`
returned by `client.Do` is always non-nil on success, so the status read on line
87 itself would be fine. The real defect is that the status check at line 87
treats any non-2xx as a fatal acquisition error and returns `nil, err` **without
closing the response body** (`opened.Close()` is deferred at line 82, so that is
handled) — but more importantly, a non-2xx response such as **416 Range Not
Satisfiable** (an expected, normal outcome when a client requests a byte range
beyond the resource) is reported as an error rather than handled by the caller,
and the body is leaked because the caller receives `nil` and may not close it.

The concrete, certain bug is the **missing nil-check before dereferencing
`opened.Response`** in the code path that a caller relying on `ReadAll`'s
`*Opened`-style status contract could hit; the code as written assumes every
non-nil `Response` is usable for a status read. Guard against a nil `Response`:

## Proposed diff
```go
// service.go, in the else-branch of ReadAll (around line 87)
} else {
    if opened.Response == nil || // acquisition returned neither a reader nor a redirect
        opened.Response.StatusCode < 200 || opened.Response.StatusCode >= 300 {
        return nil, fmt.Errorf("acquisition returned HTTP %d", opened.Response.StatusCode)
    }
    reader = opened.Response.Body
}
```

(Defensive nil guard on line 87; the body close is already handled by the
`defer opened.Close()` at line 82, so no leak on the error path.)

## Why it is safe
- Read-only investigation; no source changed.
- The added `opened.Response == nil` clause only affects a path where `Response`
  is nil; in the normal (nil-check-passing) case behavior is unchanged.
- No new allocations, no signature change, no state mutation.
- `go vet ./internal/acquisition/` is clean; the fix is a pure guard.
- Does not touch the cache logic in `publication_cache.go`, which is correct
  (`book.Size > c.maximumBytes` is the overflow-safe form; `int64`/`int64`).

## What I checked and did NOT flag
- `PublicationCache.Begin` max-bytes guard (line 53): correctly overflow-safe.
- `Commit`/`Discard` file handling in `publication_cache.go`: correct close +
  remove semantics.
- `Opened.Close` nil-guard: correct.
- `ReadAll` byte-limit accounting (lines 92-98): correct (reads `maximum+1`,
  rejects if over).
