# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/audio/scan_entry.go (scan_entry.go)
- /mnt/data/DEV/opds/internal/audio/store.go (store.go)
- Supporting context read to call behavior: item.go (Identify, cloneItem/Items), metadata_inference.go (inferFolderMetadata), probe.go (Metadata, Prober, probeContained)

## Functions checked
scan_entry.go: audioScanInfo
store.go: NewStore, SetProber, Items, Snapshot, Count, Version, Item, Scan, applyMetadata, publish, load, save, Open, probeContained

## Tooling
- `go vet ./internal/audio/` → clean
- `go test -count=1 ./internal/audio/` → ok (0.275s)
- `go test -race -count=1 ./internal/audio/` → ok (1.857s) — no race reported

## Finding
No bug found.

Ruled out (and why each is not a defect):

1. Probe-worker concurrent writes to `items[job.index]` (store.go:168–174).
   Four goroutines each write a distinct index. Each job's index is `len(items)-1`
   evaluated at the one sequential `append` during the WalkDir callback (line 148),
   so indices are unique and the slice is not lengthened again before `wait.Wait()`.
   The readers (Items/Snapshot/Item/Count/Version) touch `s.items`/`s.byID`, which are
   only reassigned in `publish()` under `s.mu.Lock()` AFTER `wait.Wait()` — during the
   probe the local `items` is never published. Race detector confirmed clean.

2. `save()` temp→Sync→Rename + `defer os.Remove(name)` (store.go:265–280).
   `name` is a unique CreateTemp path; on success it is moved to `s.cache` via Rename
   (atomic on POSIX), so `os.Remove(name)` becomes a no-op ENOENT. On failure it cleans
   the temp. No leak, and `s.cache` is never truncated.

3. `applyMetadata` failure path in the worker (store.go:170) sets
   `items[job.index].ProbeVersion = probeVersion` on a probe error. This is a
   deliberate design choice — it marks the item so it is not retried on every scan, and
   Identify-derived fields + folder metadata still populate the Item. Not a crash/race/
   leak/nil-deref, and no test asserts retry-on-failure, so it is not a defect in the
   asked-for bug classes.

4. `audioScanInfo` returns `nil, nil` for skipped files and the WalkDir callback checks
   `if fileInfo == nil { return nil }` before `fileInfo.Size()` — no nil deref.

## Proposed diff
None.

## Why it is safe
Both files pass `go vet`, the full audio test suite (incl. `-race`), and every suspect
path has a verified, non-triggering sequence under the requested bug classes.
