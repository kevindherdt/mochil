# BooboBooks overnight bug-hunt — 2026-11-12

## Files read
- internal/web/audio_playlist_view.go (playlistView)
- internal/web/audio_playlist_visible_edit.go (editVisiblePlaylist)
- internal/audio/playlist_visible_edit.go (MergeVisiblePlaylistEdit) — called by editVisiblePlaylist, read for context
- internal/audio/playlist_revision.go (PlaylistRevision, matchesPlaylistRevision, PlaylistStore.PutIfRevision)
- internal/audio/playlist.go (PlaylistStore.Get/Put/put, Add, rename, remove) — CAS lock/revision logic
- internal/web/audio_http.go (multiServer.audioView, audioArtworkURL)
- internal/web/catalogue_http.go (multiServer.library)
- internal/web/audio_collection_http.go (multiServer.validMusicEntry)

## Functions checked
playlistView, editVisiblePlaylist, MergeVisiblePlaylistEdit, PlaylistRevision, PlaylistStore.Put/Put (put), PlaylistStore.Get, matchesPlaylistRevision, validMusicEntry, audioView.

## Finding: No bug found.
`go vet ./internal/web/` is clean and `go test ./internal/web/` passes (20s). `go test ./internal/audio/` passes.

### What I verified / ruled out
- **Concurrency / lost updates (editVisiblePlaylist):** reads `stored` via `PlaylistStore.Get` (RLock), re-validates the revision inside `PutIfRevision -> put`, which takes `mu.Lock`, calls `matchesPlaylistRevision` against a fresh clone, and only commits after the check. Two clients with the same If-Match both pass the initial snapshot check, but the second `put` sees the bumped revision and returns `ErrPlaylistChanged` -> 412. No lost update, no corruption. The 20s web test suite (`TestPlaylistConditionalReplaceHTTP`, `TestVisiblePlaylistEditRetainsUnavailableReferences`) exercises exactly this and asserts the concurrent append is not erased.
- **Merge edge cases:** `MergeVisiblePlaylistEdit` is covered by `playlist_visible_edit_test.go` (reorder/remove/clear/repeat, invalid snapshots, repeated-visible-with-fewer-replacements, unseen-repeated). Confirmed by hand that surplus replacements follow old slots and unseen entries are retained (my first mental trace of "x dropped" was an arithmetic slip — the stored loop keeps every unseen entry; only seen slots consume replacements, matching the tested intent).
- **Validation:** new `edit.Entries` must already exist or pass `validMusicEntry` (music library + real item); `edit.Visible` is validated by the merge against stored. No unchecked errors; `decodeJSONRequest` and `PutIfRevision` errors both route to a status.
- **Header `ETag`:** `w.Header().Set("ETag", ...)` canonicalizes to `Etag`; `PlaylistRevision` returns a quoted hex string, consistent with the `If-Match` compare in `editVisiblePlaylist` and read back case-insensitively in tests. Not a bug.
- **playlistView:** iterates entries, skips non-music/missing libraries and items that fail `library.Audio.Item`. Uses `list.Name` for display while revisions normalize the name separately — display vs. revision contract are independent, so no wrong-behavior triggering sequence.

### Why it is safe
Every suspected concern maps to either a covered test or an intentional design choice. No race, leak, nil-deref, off-by-one, unchecked error, or premature lock release found. No change proposed.
