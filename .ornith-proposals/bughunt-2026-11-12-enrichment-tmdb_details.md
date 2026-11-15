# TMDB enrichment audit (2026-11-12)

## Files read
- `/mnt/data/DEV/opds/internal/enrichment/tmdb.go` (struct + Search/store/cached helpers for context)
- `/mnt/data/DEV/opds/internal/enrichment/tmdb_details.go` (Details, PersistDetails, saveDetailsLocked, cachedDetails, pickCertification)
- `/mnt/data/DEV/opds/internal/enrichment/tmdb_episodes.go` (SeasonEpisodes, PersistEpisodes, saveEpisodesLocked, cachedEpisodes)
- Vet: `go vet ./internal/enrichment/` -> clean. Tests: `go test ./internal/enrichment/` -> ok (cached).

## Functions checked
Details, PersistDetails, saveDetailsLocked, cachedDetails, pickCertification, SeasonEpisodes, PersistEpisodes, saveEpisodesLocked, cachedEpisodes; struct TMDB (tmdb.go) and Search/store/cached for caller/concurrency context.

## Finding: No bug found.

Ruled out against each category, with triggering sequences:

1. Resource leak / double-close: In Details and SeasonEpisodes the gate is acquired with `select { case t.gate <- ...: defer func(){<-t.gate}(); case <-ctx.Done(): return ctx.Err() }` — the gate is always released via defer on every exit path, including early error returns. `response.Body.Close()` is deferred only after `t.client.Do` succeeds (response non-nil), so there is never a nil deref and no leaked body.

2. Race / lock: `t.mu` is held only around the map mutation+disk-save in Details (lines 129-138) and SeasonEpisodes (lines 101-110); `saveDetailsLocked`/`saveEpisodesLocked` are "Locked" helpers that do NOT re-lock (no deadlock). `cachedDetails`/`cachedEpisodes` lock internally and are called outside the hold. Double-checked locking (cache check -> gate -> cache check) is correct: the second check catches the entry a concurrent holder just wrote, so no duplicate API call.

3. Unchecked errors: disk-save failures (`json.Marshal`, `os.MkdirAll`, `os.WriteFile`/`os.Rename`) are intentionally swallowed, consistent with the rest of the package (Check/PersistDetails/etc. ignore disk writes too). This degrades only to a lost on-disk cache, never a crash or corruption.

4. Nil-deref: `cachedDetails`/`cachedEpisodes` short-circuit on `!ok` before touching `entry.Created`, so an absent key never evaluates `t.now().Sub(zeroTime)` — no panic. `t.now` is set in NewTMDB (`now: time.Now`) and never nil.

5. Off-by-one: genre cap (`len(details.Genres) < 4`), episode `Number <= 0` skip, season range `0..200`, and detail-store cap `>= 2000`/episode-cap `>= 500` are all correct bounds.

## Considered, not a bug
- `cachedDetails`/`cachedEpisodes`/`Details` return the live map/slice without a defensive copy (unlike `Search`'s `cached`, which copies). Callers (`internal/web/video_episode_details.go`, `internal/web/video_title_details.go`) only read the returned map/slice — they never index-mutate or append into it — so there is no observable aliasing bug. Changing this would be scope beyond the ask.
- `save*Locked` re-marshals the whole cache map under lock on every write (up to 2000/500 entries): a latency consideration under heavy load, not a correctness bug, and consistent with existing design.
