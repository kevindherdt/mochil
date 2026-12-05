---
title: Request flow
created: 2026-12-05
updated: 2026-12-05
type: architecture
tags: [architecture]
sources: [internal/web/router.go, internal/web/next_app.go]
confidence: high
---

# Request flow

A request enters one function — `multiServer.ServeHTTP` (`internal/web/router.go:11`) —
and leaves by exactly one branch of a single `switch`. There is no middleware chain and
no third-party router: the order of the `case` arms *is* the routing policy, so where a
path sits in that file decides what it can and cannot reach.

## The three gates before the switch

Every request pays these before any path is matched, in this order:

1. **Administrator authentication** (`internal/web/router.go:12`). A failed check writes
   its own response and returns; nothing below runs.
2. **The Android module gate** (`internal/web/router.go:15`) — but only for paths that
   `androidRoute` claims, because the rest of the module gating is per-path, not global.
3. **Per-path module gating** (`internal/web/router.go:19`). A path belonging to a module
   that is switched off gets `moduleOffResponse`, which answers 503 rather than 404 — see
   [[settings-and-modules]] for why that distinction is load-bearing.

## Diagram

```mermaid
flowchart TD
    Req([Request]) --> ServeHTTP["multiServer.ServeHTTP<br/>router.go:11"]
    ServeHTTP --> Admin{"Administrator<br/>authorised?<br/>:12"}
    Admin -->|no| Denied([401 / redirect])
    Admin -->|yes| ModGate{"androidRoute and<br/>module android off?<br/>:15"}
    ModGate -->|yes| NotFound([404])
    ModGate -->|no| PathGate{"moduleForPath off?<br/>:19"}
    PathGate -->|yes| Off([503 moduleOffResponse])
    PathGate -->|no| Switch{"switch on path"}

    Switch -->|"/editor/import, /hermes"| Redir([308 redirect<br/>:43, :47])
    Switch -->|"/legacy…"| Legacy["legacyRedirect<br/>:50"]
    Switch -->|"/, /sw.js, /assets/"| App["nextApp / pwaFile / assets<br/>:54, :56, :58"]
    Switch -->|"/api/koreader/"| KoR["koReaderPlugin<br/>:240"]
    Switch -->|"/api/android/v1/login"| ALogin["androidLoginAPI<br/>:244"]
    Switch -->|"/api/android/v1/pairing"| APair["androidPairingAPI<br/>:246"]
    Switch -->|"/api/android/app.apk"| AApk["androidAppDownload<br/>:250"]
    Switch -->|"/api/android/v1/"| AApi["androidAPI<br/>:252"]
    Switch -->|"default :281"| Fallback{"dotted path that<br/>exists in static/next?<br/>:296-307"}
    Fallback -->|yes| File["serveNextFile<br/>:299"]
    Fallback -->|no| SPA["nextApp — the SPA router<br/>decides :307"]

    App --> Built{"built file exists?<br/>next_app.go:20"}
    Built -->|yes| Serve([the file])
    Built -->|no| Index([static/next/index.html])
```

## What the shape tells you

**The Android namespace is not one endpoint.** Four arms claim parts of it and the login
and pairing arms are matched *before* the catch-all `strings.HasPrefix("/api/android/v1/")`
(`internal/web/router.go:244`, `:246`, `:252`). Adding a new Android endpoint below the
catch-all makes it unreachable with no error — the catch-all swallows it and the handler
never runs.

**The last arm is the app, not an error.** There is no 404 for an unknown path: the
`default` branch (`internal/web/router.go:281`) decides between serving a real built file,
showing a not-found page, and handing the path to the SPA's own router
(`internal/web/router.go:307`). That is why a route can work in-app and 404 on reload
without any change to the server: nothing in Go knows the route exists.

**`/next/…` is a redirect, not a mount.** The app used to live under that prefix; the arm
now forwards to the same path without it, collapsing the leading run to one slash so a
crafted `//host/path` cannot become an off-origin redirect. Old bookmarks and stale APKs
still ask for it.

## Related

- [[overview]] — the process, the two shells, where state lives.
- [[settings-and-modules]] — what "switched off" answers and why not 404.
- [[legacy-shell-frozen]] — why `/legacy` still redirects instead of being deleted.
