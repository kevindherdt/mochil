---
title: Reading state
created: 2026-12-02
updated: 2026-12-02
type: architecture
tags: [architecture, invariant]
sources: [internal/reading/query.go, internal/reading/persist.go, internal/web/session_store.go]
confidence: high
---

# Reading state

Every reading surface — web, Android, KOReader — shows the same "continue" shelf,
and that is deliberate: one server function decides, so a rule change lands
everywhere at once.

## The one decision

`ListContinue` returns what is actually being read: unfinished, not dismissed, not
deliberately parked, and started, newest first
(`internal/reading/query.go:133`, with the rule stated in the comment above it).
Parked and started are methods on the position, so the status vocabulary
(`on_hold`, `dropped`) is encoded once rather than per client.

**Invariant:** do not re-implement this filter in a client. A client that filters
again drifts, and the drift shows up as a book that is "continue" on one surface
and absent on another.

## Writes are atomic

State is written temp file → `Sync()` → `os.Rename`
(`internal/reading/persist.go:237`, temp names prefixed `.reading-state-*` at
`internal/reading/persist.go:281`). The same shape appears in the smaller stores
(`internal/web/session_store.go:102`, `internal/web/cover_cache.go:154`).

**Invariant:** an in-place `WriteFile` loses data on crash and on a half-full
disk. Any new persisted store follows the rename pattern, not a shortcut.

## Related

- [[overview]] — where the state files sit relative to `config/`.
- [[settings-and-modules]] — the settings document is a *different* store with its
  own rules; do not merge the two.
