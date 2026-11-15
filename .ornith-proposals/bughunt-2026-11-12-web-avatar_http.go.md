# Bug-hunt run — 2026-11-12

## Files read
- `internal/web/avatar_http.go` (full, 247 lines)
- `internal/web/avatar_look.go` (full, 177 lines)

## Functions checked
`avatar_http.go`: `avatarDirectory`, `avatarModels`, `avatarSaved`, `avatarSelected`, `apiAvatar`, `avatarSelect`, `serveAvatarFile`.
`avatar_look.go`: `avatarFrame.valid`, `avatarBackgroundFile`, `avatarBackgroundVersion`, `saveAvatarChoice`, `avatarLook`, `avatarBackground`.
Supporting code read for context: `internal/web/avatar_textures.go` (not reviewed — outside this run's scope), `internal/web/avatar_http_test.go`, `internal/web/avatar_look_test.go`, `narration_http.go#narrationVoiceRef`.
Toolchain: `go vet ./internal/web/` clean; `go test ./internal/web/` cached ok.

## Finding
No bug found.

## What I ruled out (with triggering-sequence checks)
- **Lock handling (`avatarChoiceLock`, a pkg `sync.Mutex`)** — verified the only write paths are `avatarSelect` (lock L181), `avatarLook` (L85), and `avatarBackground` DELETE (L163); each defers `Unlock` and calls `saveAvatarChoice` *without* re-locking, so there is no double-lock/delock or lock-released-too-early. Reads (`avatarSaved`) take no lock by design and only ever read the file, and writes go temp+atomic-rename so readers never see a partial file. No sequence deadlocks.
- **Path traversal in `serveAvatarFile`** — `path.Clean`, `..` rejection (L214), underscore-folder allow-list (L219), and `EvalSymlinks` containment check (L223-228, full must start with real-root + separator) all hold. The test `TestAvatarFilesAreServedSafely` exercises the symlink-leak, literal `../`, encoded `%2e%2e`, and runtime-folder cases and expects 404 — consistent.
- **Resource leaks** — every `os.Open`/`file` in `serveAvatarFile` is `defer`-closed after the not-found guard; `avatarModels` uses `os.ReadDir` (no handle). No leak.
- **Unchecked errors** — `json.Marshal` error ignored in `saveAvatarChoice` (L55) and `json.Unmarshal` ignored in `avatarSaved` (L109). Neither can trigger `avatarChoice` marshalling failure (only strings/maps), and unmarshal failure just falls through to default selection — both intentional, not a leak.
- **Off-by-one / bounds** — `len(models) >= maxAvatarModels` (L71) is a hard cap; `valid()` zoom/x/y ranges match the test's `too much zoom`/`off the frame` 400 cases; the `maxAvatarBackgroundBytes+1` body limit + explicit `>maxAvatarBackgroundBytes` check match the too-large test. No off-by-one.
- **Nil deref** — `m.cfg.ConfigJSON()` is nil-guarded (L41); `avatarSelected` returns `""` for empty models (test expects default-first behavior).

Note (out of scope, not in my two files): `internal/web/avatar_textures.go` appears to import `crypto/sha256` and `encoding/hex` — neither is a stdlib package (should be `crypto/sha256` and `encoding/hex`). If those are real typos the `web` package would not build, which contradicts the cached `go test` result, so this is almost certainly a transcription artifact in my read rather than a defect in the assigned files. `avatar_http.go` / `avatar_look.go` have no such issue and do not import `avatar_textures.go`.

## Proposed diff
None.

## Why it is safe
Every checked path has an explicit guard, an existing passing test covering its boundaries, and a real triggering sequence is required before a behavior counts as a bug — none was found in the two assigned files.
