# Bug hunt 2026-11-18 — web frontend (Jump back in, Series list)

Surface: `internal/web/static` (Wednesday rotation). Files read end to end:
`jump-back-in.js` (158 lines) and `series-catalogue.js` (427 lines). Two defects
reproduced and fixed; both had a RED test first.

## FIXED in dac1561 — `jump-back-in.js:20-37` compared two different time units
`mergeJumpItems` sorted entries on `b.at - a.at` where a book's `at` comes from
`/api/reading` (`readingView.UpdatedAt` → `reading.Position.UpdatedAt`, stamped
`time.Now().UnixMilli`, `internal/reading/status.go:57`, `store.go:120,211,237`)
and a video/audio entry's `at` comes from `progress.updated_at`
(`video.Progress` / `audio.Progress`, stamped `time.Now().Unix`,
`internal/video/progress.go:130,151`, `internal/audio/progress.go:140,162`).
`1.7e12 > 1.7e9`, so every book outranked every video and podcast regardless of
recency, and with `perType = 4` the row was effectively "four books, then
media". Red: `a book last read yesterday does not outrank an episode watched a
minute ago` got `['yesterday', 'just-now', 'an-hour-ago']`. Fix: widen media
stamps (`mediaAt`) before the sort. The existing crowding test used 1..9 as
"timestamps" for all kinds, which hid the mismatch; it now uses whole-second
values scaled like the real payloads.

## FIXED in dac1561 — `series-catalogue.js:351` earlier page could land on another shelf
`loadEarlier` fetched the rows above the window and, on arrival, only checked
that the `.series-cover-grid` / `.series-list` wrapper existed. Switching shelf,
bucket or search fires a non-append `load()` that rebuilds a wrapper of the same
class, so the stale page prepended the previous shelf's rows onto the new list
and set `windowStart` to the old offset; the next "load more" then asked for
`windowStart + groups.length` of the new shelf and skipped that many rows. Red:
`an earlier page that arrives after the shelf changed is dropped` returned `true`
and the grid contained `books 0`. Fix: capture `loadKey()` before the fetch and
drop the answer when the view changed (`if (loadKey() !== key) return false`).

## Noted, not fixed
- `jumpDetail` treats any `item.status` other than `on_hold` as "Dropped". The
  store only ever writes `on_hold`/`dropped` (`internal/reading/status.go:19-45`
  clears the field for `reading`/`read`), and both are filtered out earlier as
  dismissed, so the branch is unreachable today — left alone rather than
  guessed at.
- `book-cards.js:104,115` interpolate `book.read_url` / `book.download_url` into
  `href` without `escapeHTML`, unlike every sibling attribute. The URLs are
  server-built and path-escaped, so no reproduction was possible; noted for a
  future pass rather than changed blind.
