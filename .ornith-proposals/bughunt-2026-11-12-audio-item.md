# BoboBooks overnight bug-hunt — run 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/audio/item.go` (104 lines) — `Item`/`Chapter` structs, `cloneItem`, `cloneItems`, `formats` map, `Identify`, `parseNumber`.
- `/mnt/data/DEV/opds/internal/audio/metadata_inference.go` (155 lines) — `inferFolderMetadata`, `inferMusicFolderMetadata`, `inferMusicFilename`, `splitMusicName`, `inferBookFolderMetadata`, `bookFolderNumber`.

## Functions checked
`cloneItem`, `cloneItems`, `Identify`, `parseNumber`, `inferFolderMetadata`, `inferMusicFolderMetadata`, `inferMusicFilename`, `splitMusicName`, `inferBookFolderMetadata`, `bookFolderNumber`.

## Verification performed
- `go vet ./internal/audio/` → clean (exit 0).
- `go test ./internal/audio/` → ok.
- `go build ./...` (whole module) → exit 0; `go build ./internal/audio/` → exit 0.
- Unusual imports (`crypto/sha256`, `encoding/hex`) are Go 1.26 stdlib reexposed packages resolved via the `golang.org/x/crypto` module requirement — they compile, not a bug.
- Callers confirmed: `store.go` calls `Identify(...)` then `inferFolderMetadata(&item)` (line 127/134, 186) and `inferFolderMetadata(item)` (237). No caller mutates through a shared backing slice that these functions would corrupt.
- No goroutines/locks/`defer`/file handles in either file → pure stateless functions.

## Finding
**No bug found.**

Ruled out against the audit checklist:
- **Race / lock too early:** no concurrency primitives exist in either file.
- **Resource leak:** no files/goutines/handles opened here; `Identify`/clone helpers are pure.
- **Nil-deref:** functions take `*Item` but callers always pass `&item`; nothing dereferences an unvalidated nil.
- **Off-by-one:** all slice indexes are guarded — `inferMusicFolderMetadata` guards `label+2 >= len(parts)` before indexing `parts[label+1]` and `parts[len(parts)-1]`; `inferBookFolderMetadata` early-returns on `len(parts) < 4` before touching `parts[len-2/len-3/len-4]`; loop `index := len(parts)-2; index >= 0` starts inside bounds.
- **Unchecked error:** the only unchecked errors are `strconv.Atoi`/`ParseFloat` where the zero/fallback value is the intended, defensive behavior (never coerces out-of-range input into a usable value — `> 0` gates on track/disc/volume).
- **Slice bounds in `Identify`:** `id[:16]` and `revision[:12]` index a 32-byte `[32]byte` SHA-256 sum; both in range.

## Proposed diff
None.

## Why it is safe
Both files are defensive, dependency-free, pure functions. Every bound-sensitive index has a preceding guard, every convertible error path falls back to a zero value that is then rejected by a `> 0`/`ok` gate, and there is no state or concurrency to race on. The audit returned the expected "clean" result.
