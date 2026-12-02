---
title: Settings and modules
created: 2026-12-02
updated: 2026-12-02
type: architecture
tags: [architecture, gotcha]
sources: [internal/settings/service.go, internal/web/wiki_http.go]
confidence: high
---

# Settings and modules

Two mechanisms that look similar and behave differently: optional **modules**
switch a subsystem off at the HTTP layer, and the **settings document** is a strict
JSON blob whose round-trip is easy to break.

## Modules answer 503, not 404

An optional subsystem checks its own dependency at the top of the handler and
answers "unavailable" when it is nil — the wiki API does exactly that
(`internal/web/wiki_http.go:25-26`, which returns
`http.StatusServiceUnavailable`). The client is expected to hide the feature when
the server reports the module off.

**Invariant:** gating goes in the handler, first statement, before any parsing or
account lookup. A nil check after the body has been read produces a confusing 400
in tests and an ugly error in the UI.

## The settings document round-trip

`Read()` injects display-only values for the browser (`password_configured`,
`effective_username` — `internal/settings/service.go:59` and `:62`). The decoder on
the way back is strict, so `Update()` must delete those fields before decoding
(`internal/settings/service.go:114-115`). Miss one and **every** save fails with
"unknown field", not just the field being edited.

This is the mechanism behind the trap recorded in `AGENTS.md:250-253`; the entry
there is the short version, this page is the why.

## Related

- [[overview]] — request routing that gets a request to these handlers.
- [[changelog-json-fields]] — the same class of bug: a strict decoder plus a
  silently-wrong key.
