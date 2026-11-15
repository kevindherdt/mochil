# BuboBooks overnight bug-hunt — internal/web

## Files read
- internal/web/android_devices.go (493 lines) — androidDeviceStore (issue/authenticate/revoke/revokeAccount/saveLocked) + Android HTTP handlers and routing switch.
- internal/web/android_diagnostics.go (76 lines) — androidDiagnostics handler + validAndroidDiagnosticReport validation.

## Functions checked
- newAndroidDeviceStore, issue, authenticate, revoke, revokeAccount, saveLocked
- androidLoginAPI, androidAPI (dispatch switch), androidDeviceAPI, androidPublication, androidPublicationPage
- forwardAndroidPath, authorizeAndroid, writeTextOnlyEPUB
- androidDiagnostics, validAndroidDiagnosticReport

## Finding
No bug found.

## Verification (what I ruled out)
- Token hashing round-trip: issue stores TokenHash = base64.RawStdEncoding(sha256([]byte(token))) where token = base64.RawURLEncoding(raw); authenticate recomputes sha256([]byte(trim(token))) and ConstantTimeCompares. Consistent (confirmed by TestAndroidDeviceTokenIsPersistentHashedAndBounced, which passes).
- Concurrency: every mutation of s.devices holds s.mu; saveLocked is only called under the lock; no unlocked reads seen.
- Save-failure rollback: issue/revoke/revokeAccount reroll to `previous` on saveLocked error (confirmed by TestFailedRevocationKeepsEveryDeviceInOrder, which passes). saveLocked's chained error propagation (Chmod→Write→Sync→Close→Rename) keeps the earliest error and only renames on success; temp is cleaned by defer os.Remove.
- Bounded device list: issue truncates to last androidMaximumDevices (16); eviction test passes.
- Diagnostics validation: the loop enforces non-decreasing event.At (`event.At < previous` → reject) and rejects private detail/oversized fields; the trailing sort.SliceIsSorted is redundant with that loop (loop already guarantees sortedness, so its ordering side-effect is a no-op) and does not change correctness. Tests in android_diagnostics_test.go pass.
- Resource handling: androidPublicationPage defers page.Reader.Close() after io.Copy; no leaked handles.

## Proposed diff
None.

## Why it is safe
No code change. Both `go vet ./internal/web` (clean) and `go test ./internal/web` (ok, all android tests pass) confirm current behavior.
