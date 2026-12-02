---
title: Two config.json files
created: 2026-12-02
updated: 2026-12-02
type: gotcha
tags: [gotcha]
sources: [AGENTS.md, config/config.json]
confidence: high
---

# Two config.json files

## The trap

Two `config.json` files exist in a running deployment and only one is live:
`config/config.json` in the repo (bind-mounted into the container) and a copy
inside the data volume. Editing the volume copy changes nothing, and the change
looks applied because the file on disk really did change. The trap is recorded in
`AGENTS.md:116-119`; `config/` also carries several `config.json.before-*` backups
that are history, not inputs.

## Mechanism

The container is launched in managed-config mode with an explicit config path, so
the server reads the mounted file at startup. A file in the volume is only read if
it is the path the process was actually given — a different name is inert data.

## The check

Before believing a config edit: `docker inspect opds-mochil-1` to read the actual
`-config` argument, or confirm the running process reports the new value
(`curl -s http://127.0.0.1:8099/about` for the build, and the settings API for the
value). A restart is required for a config change either way.

## Related

- [[settings-and-modules]] — the settings document, which is the *supported* way to
  change most of these values without editing a file.
- [[overview]] — where accounts and reading state sit, which is the other half of
  "backing up config/ is not enough".
