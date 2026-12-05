---
title: A PR against the published repo is reverted by the next publish
created: 2026-12-05
updated: 2026-12-05
type: gotcha
tags: [invariant, gotcha, release]
sources: [scripts/publish-public.sh, scripts/export-public.sh, .github/dependabot.yml]
---

# A PR against the published repo is reverted by the next publish

`kevindherdt/mochil` is **generated**. `scripts/export-public.sh` writes an allowlisted
copy, and `scripts/publish-public.sh:68` swaps it into place with `rsync -a --delete`, so
the published working tree is replaced wholesale on every publish rather than fast-forwarded.

The consequence is easy to get wrong because GitHub makes the opposite feel natural:
a Dependabot PR on `mochil` passes review, passes every gate, merges cleanly, and is still
**not a durable change**. It survives only until the next publish, which restores the tree
from `/mnt/data/DEV/opds` and silently reverts it. Before 5 Dec 2026 no Dependabot PR had
ever been merged into the published repo (`git log --grep=dependabot` was empty), so there
was no precedent to notice this by.

## The rule

Dependency upgrades are made in the **source tree** and reach the published repo through the
normal export. Never treat a green PR on the published repo as the place a bump lands.

For the two bumps that could never pass on their own, fix the *constraint*, not the PR:

- **`@playwright/test`** — the `visual` job requires the installed browser version to equal
  the pinned container tag (`ci.yml:172-179`), and Dependabot cannot edit a workflow. Every
  bump alone is therefore red by construction. Bump `package.json` and
  `ci.yml`'s `image:` together; the 42 committed baselines passed untouched on 1.65.2, so a
  browser bump does not automatically require re-recording.
- **`typescript`** — the ceiling belongs to the linter, not the compiler.
  `typescript-eslint`'s peer range stops below 7, so a 7.x PR fails `npm ci` with ERESOLVE
  before any test runs. Take the major only when that range widens.

Both are now ignored in `.github/dependabot.yml` with the reason beside the rule, because an
unexplained `ignore:` reads as a policy nobody remembers and gets deleted by the next person.

## Where to look next time

- `scripts/publish-public.sh:68` — the `rsync -a --delete` that replaces the tree.
- `scripts/export-public.sh` — the allowlist; a file present here can be absent there.
- `.github/dependabot.yml` — the `ignore:` block and the two reasons.
- `.github/workflows/ci.yml:172-179` — the Playwright drift gate.
- [[state-a-rebuild-replaces]] — the other place that looks persistent and is not.
