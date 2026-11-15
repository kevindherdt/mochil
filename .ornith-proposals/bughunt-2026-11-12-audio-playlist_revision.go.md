# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/audio/playlist_revision.go (49 lines)
- /mnt/data/DEV/opds/internal/audio/playlist_visible_edit.go (39 lines)

## Functions checked
- PlaylistRevision
- (*PlaylistStore)PutIfRevision / RenameIfRevision / RemoveIfRevision
- matchesPlaylistRevision
- MergeVisiblePlaylistEdit
- Callers read for context: playlist.put/rename/remove (matchesPlaylistRevision under lock),
  web/audio_collection_http.go (PlaylistRevision → ETag), queue.go (QueueEntry: {LibraryID, ItemID string}).
- Tests: playlist_revision_test.go, playlist_visible_edit_test.go, playlist_structure_revision_test.go.

## Build / test
- `go vet ./internal/audio/` → clean (exit 0)
- `go test ./internal/audio/` → ok

## Finding
No bug found.

## What I ruled out
- Imports `crypto/sha256` and `encoding/hex` in playlist_revision.go compile cleanly (go vet exit 0); not typos.
- `data, _ := json.Marshal(...)` in PlaylistRevision ignores the error — safe, because Playlist{Name string; Entries []QueueEntry with two string fields} never fails to marshal, so the revision hash is stable. Confirmed by TestConditionalPlaylistPutPreservesNewerEntries (nil vs empty revision match).
- matchesPlaylistRevision: `expected == ""` returns true (legacy PUT contract); otherwise EqualFold name match then revision compare. Pure, stateless, called under PlaylistStore.mu in put/rename/remove.
- MergeVisiblePlaylistEdit: keyed by comparable QueueEntry (safe multiset). Validations reject (a) a visible entry occurring more times than stored, and (b) a replacement overlapping a *seen==0* stored entry. Build preserves unseen slots, consumes replacements in stored order, and appends any surplus at the end — exactly the documented "surplus replacements follow the old slots" behavior. All parametrized cases (reorder / remove / clear visible / repeat track) and the two ad-hoc cases (repeated visible → [a,x]; unseen repeat → [x,a]) pass. No nil-deref, no off-by-one, no panic.
- Concurrency: both reviewed files are stateless/pure. PlaylistStore mutations hold s.mu across the revision-check → persist window (verified in put/rename/remove via `defer s.mu.Unlock()`), so TestOnlyOneConcurrentPlaylistReplacementWins deterministically yields 1 success + 1 conflict.

## Proposed diff
None.

## Why it is safe
Verified against real `go vet`/`go test` output, callers, and the existing test suite; no triggering sequence for a concrete defect could be named.
