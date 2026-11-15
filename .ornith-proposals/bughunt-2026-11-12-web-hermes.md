# BoboBooks overnight bug-hunt — internal/web

## Files read
- internal/web/hermes_http.go (496 lines) — the admin-only pass-through to the Hermes Agent API server.
- internal/web/hermes_inventory.go (142 lines) — read-only helper that lists what the assistant has installed (plugins/skills/tool servers) via tools/hermes-inventory on port 8643.

## Functions checked
hermes_http.go: hermesSettings, hermesConfigured, hermesURL, hermesAssistantName, hermesPersona, hermesSessionPrefix, apiHermes, hermesCall, hermesProbe, hermesStatus, hermesTest, hermesChatList, hermesChatOne, hermesRelay, hermesChat.
hermes_inventory.go: hermesInventoryAddress, hermesInventory, hermesHelperCall, hermesCatalog, hermesInstall.
(Routed/streamed helpers defined elsewhere — newHermesStreamWriter, waitForHermes, pumpHermes — are exercised by hermes_http_test.go and not in these two files.)

## go vet / go test
`go vet ./internal/web/` clean. `go test ./internal/web/` ok (fresh run, 20s; the stream/relay/error tests pass).

## Finding: No bug found

Verified and intentionally-confirmed behaviors (no concrete triggering sequence for any defect):

- Resource handling: every `*http.Response` in both files is closed exactly once — `hermesCall` callers `defer response.Body.Close()` (hermesRelay, hermesChatOne, hermesChat), hermesProbe closes both, hermesInventory closes on the error branch then defers, hermesHelperCall defers. No leak path.
- hermesChat context: `context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)` is deliberate — the reply runs to completion even if the browser disconnects so any device can open it later (documented in the function comment and covered by the streaming tests). `defer cancel()` releases the timer.
- hermesChatList pagination is bounded: `offset < 1000, offset += 100` caps the loop at 10 iterations; it also `break`s on `!page.HasMore`. Per-account filtering (skip other `opds-` prefixes, skip `message_count == 0`, chat id must match the 8–48 char pattern) is validated and matched by TestHermesChatsAreListedOpenedRenamedAndDeletedPerAccount.
- hermesChatOne path escaping: `/api/sessions/` + url.PathEscape(prefix+id), prefix validated, id validated against hermesChatIDPattern. The DELETE path clears the local playstore before the remote delete.
- Truncation/length guards: title truncated to 59 runes + "…", message/title length checks, JSON body caps (256KiB chat, 16MiB decode). No off-by-one.
- hermesInventoryAddress: rejects non-http(s) schemes and empty hosts; falls back to `<scheme>://<host>:8643/inventory`. hermesHelperCall trims the `/inventory` suffix before appending the sub-path.
- Error surfacing: hermesRelay treats 404 as non-failure (`>= 300 && != 404`); hermesChat relays server errors as `event: hermes.error` after the stream has opened, matching TestHermesChatReportsAFailureAfterTheStreamHasOpened.

Ruled out: nil-deref (response is non-nil after the `err != nil` guard in hermesInventory), data races (multiServer config is read-only during a request; streaming uses a buffered size-1 channel so the sender goroutine never blocks), lock misuse (no locks in these files). No suspicious file paths were found in either source.

## Proposed diff
None.

## Why it is safe
The code builds, vets clean, and passes the full web package test suite. Every function either closes its resources deterministically or is a pure/read-only helper, and each suspected edge case maps to an existing passing test rather than an undefended path.
