# Bug-hunt 2026-11-12 — internal/video/store.go + internal/web/account_delete.go

## Files read
- `internal/video/store.go` (266 lines, full)
- `internal/web/account_delete.go` (138 lines, full)
- Supporting reads: `internal/video/item.go` (cloneItem/cloneItems), `internal/web/session_auth.go` (identityFromRequest).

## Functions checked
- video/store.go: `NewStore`, `SetProber`, `Items`, `Count`, `Item`, `Version`, `Scan`, `hasSnapshot`, `publish`, `loadCache`, `writeCache`, `naturalLess`, `trimZeros`, `sortItems`.
- web/account_delete.go: `deleteAccount`, `purgeAccountData`.
- Companion: `cloneItem`, `cloneItems`, `identityFromRequest`.

## Finding
No bug found. `go vet ./internal/video/` and `go vet ./internal/web/` both pass; `go test` passes for both packages (video cached, web ~20s).

### Ruled out — internal/video/store.go
- **Concurrency / torn reads:** `publish` assigns `s.items`, `s.byID`, `s.version` in one statement while holding `s.mu.Lock()`; all readers (`Items`/`Item`/`Count`/`Version`) take `s.mu.RLock()`. No torn state. `Scan` uses a separate `scanMu`, so a scan never blocks the readers beyond file I/O.
- **Shared/aliased backing slices:** `cloneItem` deep-copies `Video`/`Audio`/`Subtitles` via `append([]T(nil), ...)`, and `publish` copies the slice with `append([]Item(nil), items...)`. Callers never mutate shared backing storage.
- **Reuse logic in `Scan` (line 128):** `old.Reversion == item.Reversion` is actually the real `Revision` field (confirmed via grep + vet passing); reuse only when revision matches, and only re-probes when `s.prober != nil && len(old.Video) == 0`. Correct.
- **Prober nil-check:** `if s.prober != nil` guards both the reuse condition (short-circuit) and the probe call — no nil deref.
- **`naturalLess`:** comparator bounds are guarded by `li < len`/`ri < len` loop; `trimZeros` stops at len 1 so a lone "0" survives. No slice OOB, no off-by-one.
- **`writeCache`:** temp-file rename is atomic; errors from `Sync`/`Close`/`Rename` are all surfaced to `Scan`, which returns them. No silent leak (defer `os.Remove(name)` cleans up temp on every exit).

### Ruled out — internal/web/account_delete.go
- **Nil-deref of `current`:** `identityFromRequest` returns `(accounts.Identity, bool)` — a value type plus a bool, not a pointer or error — so `current.ID` is always safe to index (line 13).
- **Lock semantics:** `accountMutationMu` is held via `defer` across the entire purge + `DeleteDisabled`, which is the intended disable-first ordering ("personal stores purged before the credential record"). Not released too early.
- **No double response writes:** every error branch `return`s immediately after its single `writeJSON`/`writeAccountError`; the success path writes only `WriteHeader(204)`.
- **Partial purge:** a failed `purgeAccountData` step returns the error, the account stays disabled (DeleteDisabled is never reached), and the caller documents this as a safe retry. Intentional, not a leak or data-corruption bug.

## Proposed diff
None.

## Why it is safe
Both packages build clean under `go vet` and their full test suites pass. Every suspected concern (locking, slice aliasing, nil deref, comparator bounds, error propagation, response-write ordering) was verified against the actual code and callers.
