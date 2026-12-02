---
title: Legacy shell is frozen until cutover
created: 2026-12-02
updated: 2026-12-02
type: decision
tags: [decision]
sources: [AGENTS.md, internal/web/router.go]
confidence: high
---

# Legacy shell is frozen until cutover

## Decision

The retired UI under `/legacy` (`internal/web/router.go:50`) takes only real bug
fixes — data loss, security, blocking. Polish, redesign and new features go to the
React app at `/`. The rule is written in `AGENTS.md:8-15`.

## Why

Two live UIs double the work for every change and halve the verification: the
visual suite drives the new app, while the legacy surface is only exercised by a
browser sweep whose own selector list is stale. Spending polish on the shell pays
out for as long as the shell survives, which is measured in weeks.

## Rejected alternatives

- **Port page by page, feature-complete** — the reader, pairing and login stay
  server pages permanently, so "port everything" was never the goal.
- **Delete the shell at cutover** — import triage still lives there; dropping it
  would remove a working path with no replacement.
- **Keep both alive indefinitely** — this is what the freeze exists to prevent.

## Cost of being wrong

A genuinely broken `/legacy` page is still visible to anyone with an old bookmark.
That is why the exception is "data loss, security, blocking" and not "anything
cosmetic": the freeze is about effort, not about leaving bugs in place.

## Related

- [[overview]] — how the two paths are routed.
- [[reading-state]] — an example of behaviour that must stay identical on every
  surface regardless of which shell serves it.
