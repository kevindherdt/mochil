---
title: Architecture overview
created: 2026-12-02
updated: 2026-12-02
type: architecture
tags: [architecture]
sources: [internal/web/router.go, internal/web/next_app.go, cmd/mochil/main.go]
confidence: high
---

# Architecture overview

One Go binary (module `mochil`) serves everything: the OPDS catalog, the JSON APIs,
the React app, the retired legacy shell, and the Android/KOReader endpoints.
Entrypoint `cmd/mochil/main.go`; HTTP wiring in `internal/web/router.go`. There is
no second process and no reverse proxy in the normal deployment.

## Two apps, two paths

The React app is served from `/` and its files are embedded under `static/next`.
`nextApp` serves a real built file when one exists and returns `index.html`
otherwise so the client-side router takes over (`internal/web/next_app.go:20-26`,
`internal/web/next_app.go:22`).

The retired shell lives under `/legacy` as a path prefix branch in the router
(`internal/web/router.go:50`), with a permanent redirect for the one import route
still reachable (`internal/web/router.go:46`). See [[legacy-shell-frozen]] for why
it still exists at all.

## Client namespaces are separate

Device traffic is routed by path prefix, not by user agent: Android under
`/api/android/v1/` (`internal/web/router.go:252`, with login and pairing handled
first at `:244` and `:246`), KOReader under `/api/koreader/v1/`, each endpoint
doing its own prefix trim (`internal/web/koreader_browse.go:293`,
`internal/web/koreader_finished.go:19`). Browser catalog and OPDS use session or
Basic auth instead.

**Invariant:** a new device endpoint belongs in that device's namespace. Pointing a
device at a browser endpoint gets it the wrong auth layer, and the failure looks
like a login bug rather than a routing one.

## Where state lives

Accounts and reading state sit **under the cache directory**, next to each other:
`accounts.json` is derived from the directory of the configured reading-state file
(`internal/web/multi_runtime.go:84`), so backing up `config/` alone loses every
account and paired device. Persistence is atomic — see [[reading-state]].

## Related

- [[settings-and-modules]] — how optional subsystems switch themselves off.
- [[changelog-json-fields]] — how release notes reach the clients.
