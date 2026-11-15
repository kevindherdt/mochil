# BoboBooks Bug-Hunt — internal/audio playlist (2026-11-12)

## Files read
- `/mnt/data/DEV/opds/internal/audio/playlist_create.go` (37 lines, full)
- `/mnt/data/DEV/opds/internal/audio/playlist.go` (265 lines, full)

Dependency files read only to resolve callers/tests and confirm behavior:
- playlist_revision.go (matchesPlaylistRevision, PlaylistRevision), queue.go (validateQueue), state_io.go (saveAudioState)

## Functions checked
playlist_create.go: `Create`
playlist.go: `OpenPlaylistStore`, `cleanPlaylistName`, `List`, `Get`, `Put`, `put`, `Add`, `Rename`, `rename`, `Remove`, `remove`, `DeleteAccount`, `copyData`, `save`

## Finding
No bug found.

## Verification (bug classes checked, with ruling-out)
- **Race**: Every mutation path (`Create`, `put`, `Add`, `rename`, `remove`, `DeleteAccount`) takes `s.mu.Lock()` and holds it across the read-check-modify-save-assign sequence; `Create`'s existence check + limit check + append all run under the same lock, so concurrent/retried creates cannot both publish (confirmed by TestPlaylistCreateIsAtomicAndAccountScoped: 16 goroutines → exactly 1 success). Reads use `RLock`. No unsynchronized shared access.
- **Resource leak**: All mutex paths use `defer s.mu.Unlock()`. `save` (state_io.go) cleans its temp file via `defer os.Remove(name)` and only renames on success. No leaked goroutine, fd, or lock.
- **Unchecked error**: `s.save(next)` is checked on every path; on failure the function returns before `s.data = next`, so an aborted write is never published (confirmed by TestPlaylistCreateFailedPersistencePreservesState).
- **Nil-deref**: `lists := s.data.Accounts[account]` may be a nil slice for an absent account, but ranging over a nil slice and `append([]Playlist(nil), nil...)` are both safe in Go. No nil map dereference anywhere.
- **Off-by-one / bounds**: Account cap is `>= 1000` in Create/Put/Add and `> 1000` in OpenPlaylistStore validation; entry cap is `> 10000` in put/Add and matches `validateQueue`'s `> 10000`. Consistent and intentional.
- **Lock released too early**: No lock is released before the function body completes; all unlocks are deferred to function exit.

`go vet ./internal/audio/` and `go test -count=1 -run Playlist ./internal/audio/` both pass cleanly. The unusual imports `crypto/sha256`/`encoding/hex` in playlist_revision.go resolve under this toolchain (probe-compiled), so there is no compilation defect.

## Proposed diff
None.

## Why it is safe
All mutation paths are fully lock-guarded with save-before-publish semantics, bounded consistently with decode-time validation, and covered by passing atomicity/persistence tests. Nothing to change.
