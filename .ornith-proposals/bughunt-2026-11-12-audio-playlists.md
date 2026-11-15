# BuboBooks Bug-Hunt — 2026-11-12 (internal/audio)

## Files read
- /mnt/data/DEV/opds/internal/audio/playlist_revision.go (49 lines, full)
- /mnt/data/DEV/opds/internal/audio/playlist_visible_edit.go (39 lines, full)

Build/vet/tests: `go build ./internal/audio/`, `go vet ./internal/audio/`, and
`go test -count=1 ./internal/audio/` all exit 0 (imports crypto/sha256 + encoding/hex
resolve in this environment).

## Functions checked
playlist_revision.go:
- PlaylistRevision(list Playlist) string
- (*PlaylistStore) PutIfRevision / RenameIfRevision / RemoveIfRevision (thin wrappers)
- matchesPlaylistRevision(lists []Playlist, name, expected string) bool

playlist_visible_edit.go:
- MergeVisiblePlaylistEdit(stored, visible, replacement []QueueEntry) ([]QueueEntry, error)

Callers / tests read to establish the contract:
- internal/web/audio_playlist_visible_edit.go (editVisiblePlaylist — If-Match revision guard, then calls MergeVisiblePlaylistEdit(stored.Entries, edit.Visible, edit.Entries))
- internal/audio/playlist_visible_edit_test.go (TestVisiblePlaylistEditPreservesUnseenEntries)
- internal/audio/playlist_revision_test.go, playlist_structure_revision_test.go (concurrency + stale-re revision guards)
- queue.go: QueueEntry{LibraryID, ItemID string} — comparable, safe as map key.

## Finding
No bug found.

## What was investigated and ruled out
- Suspicious imports (crypto/sha256, encoding/hex): verified they resolve here;
  package builds clean. Not a bug.
- playlist_revision.go PlaylistRevision: ignores json.Marshal error (`data, _ :=`)
  — Playlist{Name string; Entries []QueueEntry} never fails to marshal; not a
  reachable error path. Revision equivalence of nil vs []QueueEntry{} is explicit
  in tests (TestConditionalPlaylistPutPreservesNewerEntries) and passes.
- MergeVisiblePlaylistEdit "drop" concern: when a seen stored entry has no
  corresponding replacement (len(visible occurrences) > len(replacement)), the
  else-branch decrements seen and appends nothing — the entry is dropped.
  This is the INTENTIONAL remove/clear-visibility mechanism, exercised and
  asserted by the "remove" ([b]) and "clear visible" ([]) test cases
  (stored=[a,x,b], visible=[a,b] -> want=[b,x] and [x]). No data-loss bug:
  replacement mirrors what the client wants to keep/replace; omitting an entry
  = explicit removal. The If-Match revision check in the caller guarantees the
  snapshot passed to merge is exactly what the client saw, so no stale-driven
  drop. Overlap guard (replacement must not touch unseen stored entries) and
  phantom-entry guard (visible must be subset of stored) are both asserted by
  the error-case loop in the test.

## Proposed diff
None.

## Why it is safe
Pure, lock-free logic with no resource handling. All branches are covered by
existing passing tests; the merge semantics match the documented
"replace only what the client saw / surplus replacements follow the old slots"
contract, and the revision guard prevents concurrent/st conflicting edits.
