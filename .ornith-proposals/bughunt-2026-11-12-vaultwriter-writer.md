# BoboBooks Bug-Hunt — 2026-11-12

## Files read
- `internal/vaultwriter/writer.go` (whole file, 302 lines) — every function.
- `internal/vaultwriter/linked_move.go` (supporting file, read for context on `completeLinkedMove`).
- `internal/video/acquisition.go` (whole file, 53 lines) — every function.
- Supporting tests read to confirm intent: `linked_move_test.go`, `read_test.go`, `acquisition_test.go`.
- Verification: `go vet -count=1 ./internal/vaultwriter/ ./internal/video/` and `go test -count=1` both pass (fresh, uncached).

## Functions checked
writer.go: `New`, `Revision`, `CreateFolder`, `CreatePage`, `UpdatePage`, `MovePage`, `TrashPage`, `resolve`, `readPage`, `readPageContent`, `syncDirectory`.
linked_move.go: `completeLinkedMove`.
acquisition.go: `Open`, `pathWithin`.

## Finding
No bug found. Both packages compile cleanly and all existing tests pass.

### What was considered and ruled out
1. **`UpdatePage` TOCTOU double-check** (`writer.go` lines 111–142): reads the page, checks revision against `expectedRevision`, writes a temp file, then **re-reads** the source path and checks the revision a second time before `os.Rename`. This is intentional defense-in-depth against an external editor/Obsidian changing the page between open and rename. The temp file is always cleaned via `defer os.Remove(temporaryName)`, and after a successful rename that deferred `Remove` hits a "not exist" error that is discarded by `_` — no leak.

2. **`completeLinkedMove` sync ordering** (`linked_move.go`): syncs the destination directory *before* removing the source, and retains both names on any failure. Verified by `TestLinkedMoveSyncsDestinationBeforeRemovingOriginal` (both success and sync-failure sub-cases) and `TestLinkedMoveAcrossDirectoriesSyncsInRecoveryOrder`. The design deliberately trades atomicity for durability (never lose the only durable link); not a bug.

3. **`MovePage`/`TrashPage` `os.Link` no-clobber** (`writer.go` lines 178–183, 226–233): hard-link with `O`-EXCL semantics; `fs.ErrExist` is handled (ErrExists for move, `continue` to try a `-N` suffix for trash). The 10_000-suffix loop in `TrashPage` is bounded and returns `ErrExists` only if exhausted.

4. **`readPageContent` growing-file bound** (`writer.go` lines 281–290, `read_test.go`): `io.LimitReader(reader, MaxPageBytes+1)` then rejects anything exceeding the limit; a growing page read is bounded at `MaxPageBytes+1` and never returned truncated.

5. **`acquisition.Open` symlink-TOCTOU** (`acquisition.go`): resolves `root` and target via `EvalSymlinks`, re-validates containment with `pathWithin` at request time, opens the fully-resolved path, then stats via the open fd (`file.Stat()`, not the path). `TestOpenRevalidatesRevisionAndContainment` confirms a symlinked-in replacement is rejected with `ErrUnavailable`. No fd leak on any error branch (file.Close on all three failure exits).

6. **`resolve` traversal guards** (`writer.go` lines 236–257): rejects `.`, `..`, absolute, hidden (dot-p prefixed), and NUL-containing components; parent must stay within root after `EvalSymlinks`. `New` also validates root is a directory.

7. **`CreatePage` error/close handling** (`writer.go` lines 83–94): both a write/sync error and a close error remove the freshly created page before returning, so no orphaned empty files.

## Proposed diff
None. No change needed.

## Why it is safe
Every construct that resembles a bug (revision re-check, durable link ordering, no-clobber hard links, reader size-bounding, at-request symlink revalidation) is exercised by a passing unit test that encodes the intended triggering sequence. No unchecked error path leaks a file descriptor, releases a lock early, or drops data.
