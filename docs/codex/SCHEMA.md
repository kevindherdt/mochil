---
title: Mochil knowledge codex — schema
created: 2026-12-02
updated: 2026-12-02
type: schema
tags: [project]
sources: []
---

# Mochil knowledge codex

## Domain

Compiled knowledge about **this repository**. `/mnt/data/DEV/opds/AGENTS.md` is the
curated orientation file (gates, deploy, the traps that cost time); this codex holds
the deeper layer: how subsystems fit, which decisions won and why, and lessons
harvested from fixes. It is not a runbook (skills), not orientation (AGENTS.md), not
cross-project knowledge (the Obsidian vault wiki).

AGENTS.md says it is hand-written; findings here are the "write findings to `docs/`"
path it asks for.

## Citation rule

Every claim about code carries `path:line` — e.g. `internal/web/next_app.go:22`.
No citation means the claim is deleted or promoted into `decisions/` with its
reason. A `path:line` that no longer resolves is a lint defect, not a stale note.

## Page thresholds

A page exists when a subsystem, trap or decision has two or more mentions or is
central to one change. A single fact goes into an existing page.

## Tags

`architecture`, `decision`, `gotcha`, `lesson`, `invariant`, `perf`, `security`

## House rules

≤200 lines per page · ≥2 wikilinks per page · `index.md` and `log.md` updated on
every write · contradictions kept with both claims and dates · `AGENTS.md` wins on
anything it already states, and a page that would repeat it opens with
`> Authoritative: AGENTS.md`.

## Promote to a skill when

The page becomes a procedure — steps to release, deploy, or gate. Procedures live
in the `bobobooks-*` skills; this codex holds knowledge, not instructions.

## Checking it

```sh
python3 "/mnt/data/media/resilio/data/obsidian/notes/Wiki/_tools/wiki_lint.py" \
    docs/codex --codex --repo .
```
