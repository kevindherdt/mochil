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
gate reported clean. That round's fix was a per-line exemption for the one sanctioned fixture, which
was still an exemption by file class one level down — and the next audit found the same subnet in
three `*_test.go`/`*Test.kt` fixtures, spared by a `--exclude='*_test.go'` the previous fix had left
in place. The rule now judges the **address**, not the file: private ranges are flagged everywhere,
except a short list that are examples by convention (10.0.0.x, 192.168.1.x, 172.20.x, 10.0.2.2 from
the Android emulator, 169.254.169.254).

That is the pattern worth remembering: **an exemption by file class comes back.** Each fix narrowed
the class a little — `test/`, then `*_test.go`, then a per-line allowlist — and each time the leak
was simply already inside the next class down. Narrowing a class feels like a fix and buys one
audit. Judge the thing itself: a credential, an address, a claim about a path.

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

## The same failure in the shape of a pass

The gate was not the only thing that reported success without having run. Two more, both found the
same day, both from the same reflex — reading a signal instead of the evidence:

- **`cmd | tail -6` reports `tail`'s exit status.** A Gradle build killed mid-run by the
  `timeout` wrapped around it printed `exit code 0`, because the failure was in `cmd` and only
  `tail` decided the pipeline's status. Redirect to a file and echo `$?` instead; `set -o pipefail`
  if a pipe is genuinely wanted.
- **A test report on disk is not evidence the test just ran.** `TEST-…ServerAddressTest.xml` was
  timestamped 02:05 and cited hours later as support for an 11:58 run. Before reading a report,
  move the old one aside — a missing file that reappears cannot be stale.

Both are the export lesson one layer out: the artefact you are looking at has to be the one the
command produced, and a command has to be able to say no. A gate whose failing state has never been
seen, and a run whose output was never tied to it, are the same blank.

## The last exemption, bounded

The scan still excludes one file — itself, because it has to name the pattern it searches for. That
is the same shape as the class exemptions above, so it is bounded rather than trusted: the check
re-reads the script and refuses unless the pattern appears **exactly once**, on the `path_re`
assignment (`scripts/export-public.sh:232`). A comment quoting a real path fails, and so does a
second assignment; both were tested, along with a marker word that an earlier version used to
license extra lines — a marker anyone can copy is not a bound. The credential and address rules
needed no self-exemption at all once their regexes escaped the dots.

Related: [[legacy-shell-frozen]] is the same lesson one level up — a surface nobody exercises rots
without announcing it.

## A walkthrough nobody walked

The same blank appears in prose. `docs/DEBIAN_INCUS.md` told the reader to install
`packaging/systemd/opdshelf.service`; that file installed a binary the repository has never produced,
so it was archived — and the walkthrough went on telling people to install it. Nothing failed,
because a document cannot fail. It reads exactly as authoritative the day after its subject is
deleted.

Two cheaper checks than reading every doc:

- every `docs/…md` path named from a shipping file must exist in the export (`grep -o 'docs/[^ ]*\.md'`
  against `-f`), and
- every `install`/`cp`/`source` of a repository path must resolve in `git ls-files`.

Both are one-liners, and both catch drift the moment a file moves. The status headers are the other
half: `docs/PLAYLIST_CONDITIONAL_WRITES.md` still said "Android adoption is still pending. Nothing is
deployed" months after `MusicPlaylistClient` sent `If-Match` — a status line is a claim about code,
so it needs the same evidence as any other claim in the codex.
