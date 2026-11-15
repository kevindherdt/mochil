# BoboBooks Overnight Bug-hunt — 2026-11-12

## Files read
- `internal/settings/hermes.go` (43 lines) — `redactHermesKey`, `preserveHermesKey`
- `internal/settings/service.go` (157 lines) — `Service.Available/Read/Update`, `redactProviderSecrets`, `preserveProviderSecrets`, `decode`
- `internal/settings/service_test.go` (92 lines) — existing tests (all pass)

## Functions checked
`redactHermesKey`, `preserveHermesKey`, `Service.Available`, `Service.Read`, `Service.Update`, `redactProviderSecrets`, `preserveProviderSecrets`, `decode`.

## Verification
- `go vet ./internal/settings/` — clean.
- `go test ./internal/settings/` — `ok topdshelf/internal/settings 0.003s`.
- All 5 tests pass and each explicitly asserts the redact-on-read / preserve-on-blank behavior of the functions reviewed, so the paths I read are covered and the behavior is intentional.

## Finding
No bug found.

Ruled out:
- nil-deref / nil-map assign: every map mutation (`hermes["key_configured"]`, `sync["effective_username"]`, `providers[field]`) is guarded by a `.(map[string]any)` assertion; a JSON `null` fails the assertion and returns early, so a nil map is never reached.
- unchecked errors: `json.Marshal`, `json.MarshalIndent`, and every `decode`/`ReadSource` call are error-checked.
- resource leak: no files/connections are opened.
- off-by-one / oversize: `len(data) > MaximumBytes` boundary matches the "exceed 1 MiB" message and is applied consistently in `Update` and `decode`.
- lock races: value-re receiver copies the struct; no shared mutable state introduced here.

## Proposed diff
None.

## Why it is safe
Continue / no action needed.
