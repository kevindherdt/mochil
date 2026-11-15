# BoboBook overnight bug-hunt — 2026-11-12

## Files read
- `internal/web/android_diagnostic_store.go` (56 lines)
- `internal/web/android_distribution.go` (84 lines)

## Functions checked
- `(*androidDiagnosticStore).Append` — marshal, mutex-guarded size check/rotation, append.
- `(*multiServer).androidAppInfo` — GET guard, APK configured guard, JSON response.
- `androidReleaseNotes` — changelog lookup, wire-key mapping.
- `(*multiServer).apiChangelog` — limit clamp, list.
- `(*multiServer).androidAppDownload` — GET/HEAD guard, APK configured, open + regular-file stat, headers, ServeContent.

## Toolchain
`go vet ./internal/web/` passed (no output); `go test ./internal/web/` returned `ok` (cached). No vet/test issues.

## Finding
**No bug found.** Both files are clean.

What I ruled out:
1. **Diagnostic store rotation (append line 40-46).** Suspected risk: the `if/else if` could double-handle the file-existence cases. Verified: the `> maxBytes` branch requires `statErr == nil` (file exists); the non-existent-file case is short-circuited by `errors.Is(statErr, os.ErrNotExist)` so it falls through to `O_CREATE`, creating a fresh journal. No leak, no overwrite of existing data.
2. **ETag / X-Content-Type-Options typos (lines 80, 82).** Not typos — `ETag` and `nosniff` are deliberate wire conventions repeated verbatim in ~15 other handlers (`document_http.go`, `audio_collection_http.go`, `avatar_http.go`, `static_http.go`, etc.) and asserted by their tests. Consistent, intentional.
3. **Resource leak in androidAppDownload (line 71).** `file` is closed via `defer`; `ServeContent` reads from it and returns before the defer runs. Verified no early return skips the close.
4. **Regular-file guard (line 73).** `info.Mode().IsRegular()` correctly 404s on directories/sockets, matching the pattern used by `audio_download`/`document` handlers.

## Proposed diff
None.

## Why it is safe
Neither file has a concrete triggering sequence for a race, leak, unchecked error, nil-deref, or off-by-one. The store is fully mutex-guarded with correct existence handling; the download handler defers the close and guards against non-regular files. Existing tests already cover the download (GET + HEAD) and info paths.
