---
title: A check nobody runs is not a check
created: 2026-12-05
updated: 2026-12-05
type: gotcha
tags: [gotcha]
sources: [scripts/check-android-apk.sh, compose.override.yaml, AGENTS.md]
confidence: high
---

# A check nobody runs is not a check

## What happened

The dev box advertised `0.2.11` to phones while serving an APK that installs as `0.2.1`. The
mismatch survived dozens of releases with every gate green.

`scripts/check-android-apk.sh` existed the whole time and detects it in one line. It had **no
caller**: not CI, not a make target, not a deploy script. It was written after an earlier incident

— its own header records a mount stuck on a 0.1.16 build while the server advertised 0.1.62 — and
then nothing invoked it again.

## Why it drifts

The APK is not compiled with the server. It arrives through a mount, one line in
`compose.override.yaml:11`, pointing at a file under `artifacts/releases/` that is gitignored
(`.gitignore:11`). The override file is gitignored too (`.gitignore:8`), so **neither the pointer
nor the file it names is ever in a diff**: the version a phone is *offered* comes from
`internal/web/android_distribution.go:73` compiled into the binary; the version it *installs as*
comes from `android/app/build.gradle.kts`; and the two are joined by an edit no reviewer sees.

Every other gate stayed green because they all look at source, and the drift is entirely in an
artifact. `go vet`, `-race`, module sizes, the Lua suite, the frontend suite and the bundle budget
are all correct statements about code that cannot see the mount.

## The rule

When a property lives in a file that is not in the diff — a mount, a release asset, a generated
artifact, a pinned image tag — the check that reads it has to be **in the path people already
walk**, not beside it. After a deploy: `./scripts/check-android-apk.sh`. After a version bump:
`aapt2 dump badging <apk> | head -1` must show the new name and code.

Announcing a skip is not the same as running the check, and a check that silently passes when it
did not run is worse than no check, because it reports success. The codex pre-commit hook had the
same shape: it printed "skipping codex lint" on every commit on the one machine that had the
linter, because the path to it was never configured. Same defect, different gate.

## Two ways to see it

- The mount disagrees with `VERSION` → `check-android-apk.sh` says so in one line.
- The APK is right but the binary is old → the update screen offers a version the app already has,
  and nothing looks wrong until a user reports "no update available".

## Related

- [[overview]] — where `artifacts/releases/` and the compose mount sit in the process.
- [[a-static-closure-cannot-see-who-loads-a-file]] — the same blind spot in a different medium:
  a check that cannot see the input it is meant to guard.
- [[legacy-shell-frozen]] — another case of a rule that only holds if something enforces it.
