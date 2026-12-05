---
title: An export rule nobody has seen fail is not a rule
created: 2026-12-05
updated: 2026-12-05
type: gotcha
tags: [gotcha, security]
sources: []
---

# An export rule nobody has seen fail is not a rule

`scripts/export-public.sh` shipped a real LAN address through four consecutive exports while
printing `clean`, and was wrong in three more ways that all looked identical from the outside:
a rule that runs and passes is indistinguishable from a rule that never sees the file. The
script's own output is the only evidence anyone has, so it has to be *made* to fail before it
is believed.

## The three shapes it took

**The copy.** The script rsynced working-tree directories. `.gitignore` was correct the whole
time — the export simply never consulted it, and 24 untracked files shipped, including a built
`internal/web/static/next/`. Fixed by driving the copy from `git ls-files`, which makes the
export a projection of the commit (`scripts/export-public.sh:83`).

**The scan.** The credential scan skipped directories named `test`. `internal/web/koreader_plugin/test/run.lua`
therefore went unscanned, and a real `192.168.50.14:8099` shipped through four exports while the
gate reported clean. The fix is suffix-based exclusion plus a **per-line** exemption for the one
sanctioned fixture — the exemption is on the assertion, not the file, so the rest of that file is
still scanned.

**The lists.** `private_paths` entries were trusted, and five matched nothing; `dirs/` entries were
read with `|| continue`, so a renamed directory shipped nothing and reported success. Both now stop
the export and name themselves (`scripts/export-public.sh:103`, `:151`).

## The invariant

Every name in a shipping list is a **claim**. `private_paths`, `dirs`, `root_files` and `excludes`
all assert that a path exists and does something. A dead entry is worse than a missing one: the
missing one fails loudly at commit time, the dead one is a decoy that makes the next real exclusion
look tested.

The one exception is a *defensive* exclusion — `*.keystore`, `.signing/`, `build/`. Those guard
against a force-added file and are correct precisely because they usually match nothing. Say which
kind an entry is; that is the comment at `scripts/export-public.sh:51`.

## Proving it

Inject the thing the rule is meant to catch, watch the export refuse, remove it, watch it pass.
Four `/mnt/data/` paths were re-injected this way and each was flagged; a nonexistent `dirs/` entry
and a fake `private_paths` entry were each caught. Anything less is a claim about a script, not a
demonstration of one.

Related: [[legacy-shell-frozen]] is the same lesson one level up — a surface nobody exercises rots
without announcing it.
