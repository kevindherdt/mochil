# BuboBooks Bug-Hunt — 2026-11-12 (internal/audio)

## Files read
- /mnt/data/DEV/opds/internal/audio/queue.go (138 lines, full)
- /mnt/data/DEV/opds/internal/audio/remap.go (121 lines, full)

For context/verification I also read: progress.go, store.go, state_io.go,
and the tests queue_test.go, queue_validation_test.go, remap_test.go,
progress_concurrency_test.go, progress_finish_test.go.

Build/vet/tests: `go vet ./internal/audio/` exit 0, and
`go test -count=1 ./internal/audio/` exit 0 (ok, 0.402s).

## Functions checked
queue.go:
- OpenQueueStore(path)
- (*QueueStore) Get / Put / putLocked / Add / Remove / DeleteAccount
- validateQueue(account, entries)
- save(data)

remap.go:
- Remap.Reverse()
- (Remap) entry(library, e)
- (*QueueStore) Remap
- (*PlaylistStore) Remap
- (*ProgressStore) Remap

Callers / tests read to establish the contract:
- internal/web/music_names_apply.go: carryTrackHistory applies the same Remap to
  queue/favourites/playlists/progress; ledgerRemap builds ids from musicrename
  ledger Moves, i.e. a flat 1:1 old-id -> new-id map (one old file -> one new
  file). Undo passes the reverse of that same flat map. No caller ever feeds a
  chained/overlapping map.
- internal/audio/remap_test.go: asserts library scoping (a same-id entry in a
  different library is untouched), that queue/playlist/progress all remap, and
  that the more-re recent progress is kept on merge.

## Finding
No bug found.

## What was investigated and ruled out
- ProgressStore.Remap merge (line 103): `if existing, taken := out[...to]; !taken
  || old.UpdatedAt > existing.UpdatedAt` — the new id is overwritten only when it
  was unoccupied or the moved-in record is strictly newer; a tie keeps the record
  already under the new id (matches the doc comment and TestRemapKeepsTheMoreRecentProgress). No data loss.
- ProgressStore.Remap key deletion + rollback (lines 96-118): the old key is
  deleted before the merge, and `changed` is set whenever a key leaves the map,
  so a save is always attempted when content actually changed. On save failure
  `s.data` is restored from the pre-save copy (`saved := s.data`) — progressData
  holds no mutex, so the shallow copy is a valid rollback. version++ only on
  success.
- Map-copy safety (line 94): Progress values contain only value-type fields
  (strings/float64/int64/uint64/bool), so the shallow per-account map copy is
  deep enough; no shared pointer/slice aliasing across old and new stores.
- QueueStore/PlaylistStore.Remap rollback: `s.data` is only assigned AFTER a
  successful save (next built separately), so a failed save leaves in-memory
  state untouched — same pattern as putLocked.
- Slice aliasing in queue.go Add/Remove: the copy `append([]QueueEntry(nil),
  s.data.Accounts[account]...)` gives a fresh backing array, so the later
  `append(entries, entry)` / `out := entries[:0]` re-idiom never mutates the
  stored slice. Verified comparable QueueEntry used with == / slices.Equal.
- Concurrency: every public method takes mu before touching s.data; save is only
  ever called under the lock. RLock in Get/List/Snapshot/Version. No lock released
  too early, no read without RLock.
- The only theoretical defect (a multi-entry remap a->b,b->a swapping keys) would
  mis-merge progress, but no real caller builds a chained/overlapping map — the
  rename flow yields a flat 1:1 map, so there is no reachable triggering sequence.

## Proposed diff
None.

## Why it is safe
Pure data-structure logic with correct locking throughout, full save/rollback,
and passing vet + tests. Every suspected edge case either matches the documented
contract or is unreachable given the flat 1:1 maps the rename flow produces.
