---
title: A tool cannot read a secret the gateway keeps
created: 2026-12-05
updated: 2026-12-05
type: gotcha
tags: [project, tools, hermes]
sources: [tools/hermes-home/home.py, tools/hermes-home/test_home.py]
confidence: high
---

# A tool cannot read a secret the gateway keeps

A standalone tool under `tools/` is not a Hermes feature. It runs as an MCP child process, and the
gateway **strips the credentials Hermes itself consumes** from that child's environment — `HASS_TOKEN`
is one of them. Hermes builds the child env in `_build_safe_env`, which withholds every name it reads
itself, and an entry rendered from one whole `${HASS_TOKEN}` that does not resolve under the
connecting profile is dropped as an absent reference rather than passed as a literal. The failure
therefore looks like a missing setting rather than a missing secret.

Hermes pins `HERMES_HOME` for every stdio child on purpose, so that pin is what makes the fix
portable: the child always knows which profile it serves.

## The rule

Read the value from the profile's own `.env`, not from `os.environ`. `HERMES_HOME` is always passed
to the child and names the right profile, so `HOME/.env` and `HOME/.env.local` are the reliable
source, in that order of precedence (`tools/hermes-home/home.py:233`). Keep `os.environ` first: a real
environment variable still wins when something sets one explicitly.

Each profile has its own `.env`, so the token may exist in exactly one of them. Here `HASS_TOKEN`
lives only in `profiles/companion/.env`; `from_env()` under any other profile correctly raises
rather than silently talking to Home Assistant unauthenticated (`tools/hermes-home/home.py:267`).

## Why not a fixed profile path

Hard-coding `~/.hermes/profiles/companion` would break every other profile and every future rename.
Reading `HERMES_HOME` keeps the tool correct no matter which profile launches it.

## Verified

`from_env()` under `HERMES_HOME=/root/.hermes/profiles/companion` loads the token and parses the one
speaker; `python3 -m unittest test_home` passes 11/11. Note this repository's Python has no
`pytest` — the suite is `unittest`, run it directly.
