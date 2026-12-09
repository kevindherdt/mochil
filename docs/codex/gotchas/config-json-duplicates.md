---
title: Two config.json files
created: 2026-12-02
updated: 2026-12-09
type: gotcha
tags: [gotcha]
sources: [AGENTS.md, compose.yaml, deployment/bootstrap.json]
confidence: high
---

# Two config.json files

## The trap

Two `config.json` files exist in a running deployment and only one is live: the
repo's live `config.json`, which sits in `config/` and is bind-mounted into the
container, and a copy inside the data volume. Editing the volume copy changes
nothing, and the change looks applied because the file on disk really did change.
The trap is recorded in `AGENTS.md:157-160`; `config/` also carries several
`config.json.before-*` backups that are history, not inputs.

`config/` is gitignored apart from `config/.gitkeep` (`.gitignore:6`), so the live
file exists in a working copy and never in a checkout. That is why this page cites
the tracked wiring below instead of the file itself: a citation has to be a path a
reader of the repository can open.

## Mechanism

`compose.yaml:22` starts the container in managed-config mode — `-config
/config/config.json -config-template /bootstrap/config.json` — and `compose.yaml:43`
mounts the host's `./config` (override with `MOCHIL_CONFIG_PATH`) onto `/config`,
while `compose.yaml:44` mounts `deployment/bootstrap.json` read-only over the
template path. The baked-in template is what seeds a first start; after that the
server reads the mounted host file at startup. A file in the volume is only read if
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
