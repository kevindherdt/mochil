# BoboBooks Overnight Bug-hunt — 2026-11-12

## Files read
- internal/web/jellyfin_catalogue_http.go (all 235 lines)
- internal/web/jellyfin_http.go (all 314 lines)

## go toolchain
`go vet ./internal/web/` clean; `go test ./internal/web/` returns `ok` (cached).

## Functions checked
jellyfinLibraries, jellyfinLibraryByID, jellyfinVideoByID, jellyfinAudioByID,
jellyfinSeriesByID, jellyfinSeasonByID, jellyfinItems, jellyfinShows,
jellyfinItemRoute, jellyfinRequestToken, jellyfinIdentity, jellyfinUser,
jellyfin, queryInt, jellyfinPlaybackInfo, jellyfinVideoStream,
jellyfinAudioStream, jellyfinProgress, isJellyfinPath.

## Finding
No bug found.

### Candidate investigated and ruled out
jellyfinShows (jellyfin_http.go:154-195) builds `parts` from a `/Shows/<x>/Seasons`
or `/Shows/<x>/Episodes` request and calls `m.jellyfinSeriesByID(parts[0])`.
At first glance parts[0] looks like a raw show name, but jellyfinSeriesByID
compares against `jellyfin.ID("series", seriesKey(...))` — a hashed series key.
Verified against the test TestJellyfinTVLibraryExposesSeriesAndSeasons: the test
drives `/Shows/`+seriesID+`/Seasons` where seriesID is `Items[0]["Id"]`, i.e. the
hashed series ID produced by jellyfinItems/jellyfin.Series. So parts[0] is a series
ID, consistent with the other two callers of jellyfinSeriesByID (jellyfinItems'
`parent` from `/Items?ParentId=` at catalogue line 131, and jellyfinItemRoute's
`suffix` from `/Items/<id>` at catalogue line 214). No show-name path reaches this
function, so there is no real triggering sequence — the route is correct within
this codebase's own contract.

### Other checks (ruled out)
- Resource handling: jellyfinVideoStream/jellyfinAudioStream open the file and
  `defer file.Close()` before ServeContent; Open errors are checked (404 on error).
- No nil deref: Video/Audio nil-ness is guarded before use everywhere.
- No off-by-one / race / lock issues in these two files.
- decodeJSONRequest body caps (16KB / 64KB) and queryInt default (0) are intentional.

## Proposed diff
None.

## Why it is safe
No change proposed; both files are internally consistent and covered by existing
tests (TestJellyfinTVLibraryExposesSeriesAndSeasons exercises the /Shows/ route).
