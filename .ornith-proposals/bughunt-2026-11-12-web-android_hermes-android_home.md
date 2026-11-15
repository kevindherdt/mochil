# Bug-Hunt 2026-11-12 — internal/web

## Files read
- `internal/web/android_hermes.go` (26 lines) — `androidAdministratorForward`, `androidHermes`, `androidAvatar`
- `internal/web/android_home.go` (44 lines) — `androidHome`

## Functions checked
- `androidAdministratorForward` (gate + forward)
- `androidHermes` / `androidAvatar` (thin wrappers)
- `forwardAndroidPath` (request re-pathing) in `android_devices.go`
- `androidHome` (three bounded lanes) in `android_home.go`
- helpers: `videoProgressViews`, `audioProgressViews`, `readingViews`, `readingAccount`, `identityFromRequest`, `authorizeAndroid`

## Finding
No bug found.

## What I ruled out
- **`androidAdministratorForward`** — gate: `if m.accounts != nil` require a valid admin identity else 403; else bypass. Tests `TestAndroidHermesIsForAdministratorDevicesOnly`, `TestAndroidAvatarIsForAdministratorDevicesOnly`, and `TestAndroidDevicesOfOrdinaryAccountsCannotChangeServerWideSettings` all pass, confirming reader→403 and owner→200. The `m.accounts == nil` bypass matches the documented intent (no accounts configured ⇒ no auth), not a leak.
- **`forwardAndroidPath`** — clones request, sets `forwardURL.Path = to + strings.TrimPrefix(r.URL.Path, from)`. `from` always matches the matched route prefix, so TrimPrefix yields the sub-path. No leak (in-process forward, no new connection), no body tampering.
- **`androidHome`** — GET-only; each lane guarded by its `m.* != nil` check; sorts descending by `UpdatedAt` (fine with `sort.Slice`, non-stable but only used to pick top-5 by recency) and caps each lane at `androidHomeSectionLimit = 5`. `videoProgressViews(account, progress, true, 5)` and `audioProgressViews(account, progress, "", 0, true, 5)` both match their signatures exactly (verified against the defs). No nil deref, no leak, no off-by-one.
- `go vet ./internal/web/` clean; `go test ./internal/web/ -run 'TestAndroidHermes|TestAndroidAvatar|TestAndroidDevices'` → ok (0.492s).

## Proposed diff
None.

## Why it is safe
All paths exercised by existing tests pass; signatures and guards line up with the helper definitions; no resource leak, race, nil-deref, or boundary error reachable.
