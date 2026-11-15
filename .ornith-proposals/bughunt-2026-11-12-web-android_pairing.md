# BoboBooks overnight bug-hunt (2026-11-12)

## Files read
- `internal/web/android_pairing.go` (213 lines) — TV pairing store + HTTP handlers + template.
- `internal/web/android_podcast.go` (47 lines) — bounded podcast-show listing endpoint.
- Supporting reads (grep/read to verify behavior, not the day's review targets):
  - `internal/web/podcast_summary.go` — `summarizePodcastFeeds`.
  - `internal/podcast/store.go` — `(*Store).Feeds`.

## Functions checked
- `androidPairingStore.create`
- `androidPairingStore.approvalToken`
- `androidPairingStore.approve`
- `androidPairingStore.exchange`
- `androidPairingStore.pruneLocked`
- `(*multiServer).androidPairingAPI`
- `(*multiServer).androidPairingPage`
- `(*multiServer).androidPodcastShows`

## Finding
No bug found.

## What I ruled out
- **In-place filter `filtered := all[:0]` (android_podcast.go, line 26).** This reuses `all`'s backing array. Safe because the append index (`len(filtered)`) never exceeds the current `range` index; `Feeds()` always returns a non-nil slice (verified `store.go:Feeds` uses `make`), so `all[:0]` never hits a nil slice. `sort.Slice` then reorders the same backing array harmlessly.
- **`int(codeRaw[i]) % len(alphabet)` bias (android_pairing.go, line 54).** Alphabet length is 32; `crypto/rand.Read` yields bytes 0-255, and 256 % 32 == 0, so residue distribution is exactly uniform (each residue hit 8 times). No entropy bias.
- **Constant-time compare panic on length mismatch.** `subtle.ConstantTimeCompare` returns 0 (not panic) when lengths differ; used for code comparison in `approvalToken`/`approve`. Safe.
- **Locks.** Every store method uses `defer s.mu.Unlock()` after a single `Lock()`. `pruneLocked` is only ever called while the lock is held. No double-lock or early-release.
- **`exchange` delete-after-issue.** Credential is requested, then the pending entry is deleted under the same lock; on issue error it returns `"failed"` without deleting (pairing remains for retry), which is the intended behavior. No leak, no race.
- **Pagination bounds (android_podcast.go).** `end := min(len(filtered), offset+limit)`; `filtered[offset:end]` is always in bounds. `offset` reset to 0 when `> len(filtered)` is odd but not a bug.
- **CSP typo on line 208** (`frame-ancestors`, `charset=utf-8`) is cosmetic, not a security-correctness bug; left out of scope.

## Proposed diff
None.

## Why it is safe
All paths are bounded, every lock is released via defer, crypto output is uniform, and the slice/HTTP boundary logic is bounds-correct. Existing `internal/web` tests pass (`go vet` clean, `go test ./internal/web/` ok).
