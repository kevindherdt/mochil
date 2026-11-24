# Playlists in the web app

The retired legacy music page was the only place a playlist could be made, renamed, reordered or deleted. The
server kept the whole API (`/api/audio-playlists`, account-scoped, revision-guarded) and the Android app still uses
it, so the web lost a capability without losing the machinery. This is the plan to put it back in the React app,
with no server change.

## What the API already gives us

| Request | Meaning |
| --- | --- |
| `GET /api/audio-playlists` | every playlist for the account, each with its resolved tracks (`audioView` items) |
| `GET /api/audio-playlists?view=summary` | the same list, thinner — for the picker |
| `POST /api/audio-playlists {name}` | create; `409` when the name is taken, `400` for a bad name |
| `GET /api/audio-playlists/{name}` | one playlist, plus `ETag` (the revision) |
| `PATCH /api/audio-playlists/{name} {name}` + `If-Match` | rename; `412` if someone else changed it |
| `POST /api/audio-playlists/{name} {library_id,item_id}` | append one track |
| `PUT /api/audio-playlists/{name} [entries]` + `If-Match` | replace the whole list — reorder and remove |
| `DELETE /api/audio-playlists/{name}` + `If-Match` | delete |

Entries are `{library_id, item_id}`, and the server validates that the item is a real track in a **music** library,
so nothing here can invent a track.

## Decisions

1. **Playlists are account-wide, so the routes are too.** `/playlists` and `/playlists/$name` — not
   `/library/$id/playlists`. The API has no library scope for them, and pretending otherwise would mean the same
   playlist appearing once per shelf.
2. **Reorder is a whole-list PUT, not a drag.** The server's contract is "these are the entries, in this order", so
   up/down moves the array and sends one request with `If-Match`. Drag-and-drop would need a primitive the app does
   not have, and would be unreachable by keyboard — the editor already proved that keyboard-first is the bar here.
3. **Every write sends the revision it read.** Rename, delete and replace are all `If-Match`-guarded; a `412` is
   shown as "this playlist changed in another window or on your phone — reloaded", and the screen refetches. Silently
   overwriting someone else's edit is the one outcome worth avoiding.
4. **One new primitive, no more:** `lib/http` grows an optional `headers` argument (the API is revision-based, so
   `If-Match` has to travel) and `Envelope` gains `etag`. Everything else is composed from `ui/`: `Menu` for
   "Add to playlist", `Composer` for the create/rename dialogs, `MediaList` for the rows, `Button`/`Inline`/`Text`.
5. **Two doors in, and only music.** A "Playlists" button on the music shelf toolbar, and "Add to playlist" on a
   track row (in both the album tracklist and the Now Playing screen). Audiobooks and podcasts are excluded because
   the server rejects their items with `400` — a menu that always fails is worse than none.

## Files

- `web/src/lib/http.ts` — `headers` option; `etag` on the envelope.
- `web/src/features/library/api/playlists.ts` — schemas + the seven calls; maps `409`/`412` to typed errors so
  screens never parse status codes.
- `web/src/features/library/PlaylistsView.tsx` — the list, create, rename, delete.
- `web/src/features/library/PlaylistDetailView.tsx` — tracks, play all, move up/down, remove, rename, delete.
- `web/src/features/library/AddToPlaylist.tsx` — the menu shared by the track row and Now Playing.
- `web/src/app/router.tsx` — the two routes.
- `web/src/features/library/screens/LibraryScreen.tsx` — the Playlists button (music only).
- `web/src/features/library/AudioGroupTracks.tsx`, `screens/AudioDetailScreen.tsx` — the menu on a track.

## Tests

- `api/playlists.test.ts` — the envelope shapes, `If-Match` on every write, `409` → `DuplicateNameError`,
  `412` → `ConflictError`, and that a reorder sends exactly the new order.
- `PlaylistDetailView.test.tsx` — a move sends one PUT with the swapped order; the last write wins the ETag
  (no double-send of a stale revision); removing the last track leaves an empty playlist rather than deleting it.
- Loading, empty and error states are the existing `Async` behaviour, so they are not re-tested per screen.
