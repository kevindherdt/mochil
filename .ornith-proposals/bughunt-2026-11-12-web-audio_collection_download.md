# BoboBooks overnight bug-hunt — web/audio_collection

## Files read
- internal/web/audio_collection_download.go (full, 180 lines)
- internal/web/audio_collection_http.go (full, 265 lines)

## Functions checked
- safeArchiveName, validateAudioArchiveItems, playlistDownloadItems
- downloadAudioPlaylist, audioGroupDownload, streamAudioArchive
- apiAudioQueue, apiAudioFavorites, apiAudioPlaylists
- audioPlaylistCollection, audioPlaylist, validMusicEntry

## Finding
No bug found.

## What I verified / ruled out
- Resource leak / double-free in streamAudioArchive: every code path closes `file`.
  Success path closes once; statErr and headerErr close before break; openErr path
  never touches `file` (Open returned nil). No leak.
- Unchecked errors: the only discarded error is `_ = writer.Close()` after the loop,
  which is intentional (client already gone; response bytes already flushed). Every
  Open/Stat/CreateHeader/io.Copy error is checked and breaks the loop.
- nil-deref: `entry.library.Audio` is guaranteed non-nil because playlistDownloadItems
  and audioGroupDownload both filter to `library.Audio != nil` before the slice is
  built; validated in the loop of audio_collection_http.go as well. `opened.Path` is
  on a value Item returned only after a successful Open.
- Off-by-one: `width := len(fmt.Sprint(len(items)))` paired with `fmt.Sprintf("%0*d ...",
  width, index+1, ...)` covers index 1..len(items) exactly.
- Integer arithmetic: `Item.Size` is int64; `validateAudioArchiveItems` checks
  `total > maximumAudioArchiveBytes - entry.item.Size` (i.e. total+size > cap) BEFORE
  adding, preserving the invariant total <= cap with no overflow. `Identify` only ever
  sets Size > 0, so the `Size <= 0` guard is defensive.
- Concurrency: audioArchiveSlots is a shared buffered(2) channel used as a non-blocking
  gate (select with default -> 429); slot is released via defer, no leak.
- Filename sanitization: safeArchiveName strips `/ \ * : ? " < > |` and control runes,
  and filepath.Base(opened.Path) strips directories, so no zip entry can traverse.

## Why it is safe
All error paths are handled, resources are closed exactly once, arithmetic is bounds-safe,
and the concurrency gate releases its slot via defer. No real triggering sequence for a
failure exists.
