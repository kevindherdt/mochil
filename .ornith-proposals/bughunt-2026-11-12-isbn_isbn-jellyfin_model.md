# Bug-hunt run — 2026-11-12

## Files read
- internal/isbn/isbn.go (84 lines, read in full)
- internal/jellyfin/model.go (65 lines, read in full)

## Functions checked
- isbn: Clean, valid13, valid10, check13, Normalize
- jellyfin: ID, NewUser, Library, Video, Series, Season, Audio, nonempty

## Finding
No bug found. Both files compile under `go build ./...`, pass `go vet` (both packages), and the `isbn` package passes `go test -count=1` (ok, 0.007s). jellyfin has no test files but builds cleanly and is a pure, dependency-free DTO boundary.

## What I ruled out (with evidence)
- Concurrency / locks / races: neither package touches goroutines, mutexes, or channels. N/A.
- Resource leaks / unclosed handles: no files, HTTP clients, or connections opened in either file. N.A.
- Unchecked errors: no function returns an error; the only error-returning function (isbn.ParseAnswer) is in ask.go, not reviewed here. N/A.
- Nil dereference: no pointer receivers with unchecked nil; map/index bounds are all length-checked (see below).
- Off-by-one in checksums: verified the ISBN-13 validator and generator agree. valid13 and check13 use identical weighting (odd index -> weight 3, even -> 1). check13 returns `rune('0'+(10-sum%10)%10)` for the 13th digit whose weight is 1, so full-13 sum is ≡ 0 (mod 10) iff the check digit is correct — consistent with valid13. Confirmed by tests: "0306406152" -> "9780306406157" and "0-8044-2957-X" -> "9780804429573".
- Clean()/Normalize edge cases: Clean keeps digits plus an 'X'/'x' only when it is the final byte (i==len-1), so a mid-string 'X' is dropped (e.g. "9780001X002030" -> "9780001002030", 12 digits, fails valid13). valid10 allows 'X' only at index 9. Normalize's 10->13 path: base = "978"+digits[:9] (12 chars) + check13(base) (1 char) = 13 chars; no slice overreach. All covered by TestNormalizeAcceptsOnlyCorrectISBNsAndConvertsTen.
- jellyfin ID(): environment Go 1.26 renames stdlib to crypto/sha256 (real Sum256, 32-byte) and encoding/hex (real hex.EncodeToString). ID computes SHA-256 over "bobobooks-jellyfin\x00"+kind+"\x00"+value, takes sum[:16] (first 16 of 32 bytes), hex-encodes -> stable 32-char id. Deterministic and collision-resistant; callers compare jellyfin.ID(...) for equality (lookups), which is exactly what a deterministic hash is for. No bug.
- jellyfin Library: `itemType` is always "CollectionFolder" (switch never changes it). Intentional — a library maps to a CollectionFolder type in the JellyFin catalogue schema, not a bug.
- jellyfin callers verified: jellyfin.Video/Series/Season/Audio/NewUser/Library/ID are all used from internal/web/*_jellyfin*.go with argument orders matching the signatures. No mismatched calls.

## Proposed diff
None.

## Why it is safe
No change proposed; the code is correct as-is. Marking the reviewed files clean.
