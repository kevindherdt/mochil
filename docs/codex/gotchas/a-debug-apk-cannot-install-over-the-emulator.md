---
title: A debug APK cannot install over the emulator
created: 2026-12-09
updated: 2026-12-09
type: gotcha
tags: [gotcha, android, signing]
sources: [android/app/build.gradle.kts, scripts/android.sh, AGENTS.md]
---

# A debug APK cannot install over the emulator

The TV emulator runs an **optimized** build: signed with the real `mochil` key from
`android/.signing/release.env` (`MOCHIL_KEYSTORE_PATH`). `:app:assembleDirectDebug` is
signed by Gradle's own debug keystore instead, because only `release` and `optimized`
name a `signingConfig` (`android/app/build.gradle.kts:145-165`) — so installing it over
the emulator fails with
`INSTALL_FAILED_UPDATE_INCOMPATIBLE: … signatures do not match newer version`.

`-r` cannot get past that, and the tempting fix — uninstall, then install — throws away
the encrypted Jellyfin connection, the paired-device state and the reading progress the
emulator is being used to test.

## The rule

Install `:app:assembleDirectOptimized` on the emulator, and check the certificate before
installing anything else:

```sh
/root/Android/Sdk/build-tools/37.0.0/apksigner verify --print-certs <apk> | grep SHA-256
adb -H <pc> -P 5038 -s emulator-5554 install -r <apk>
```

The installed app's own digest is the one to match — pull it and read it rather than
guessing from the build type:

```sh
adb shell pm path net.kdhmedia.mochil      # then `adb pull` the base.apk
```

Both the emulator build and the APK the box serves come from the same release key
(`scripts/android.sh:20-26` sources `release.env` when it is present), so a digest that
matches the installed app also matches what a release will ship. A **worktree** has no
`android/.signing/` — it is gitignored — so a builder in `.worktrees/<id>` builds with
whatever key its own tree has and can produce an APK with a different digest than the
same commit built here.

## Where to look next time

- `android/app/build.gradle.kts:133-165` — the two signing configs and which build types
  actually use them.
- `scripts/android.sh:20-26` — where the release key enters a local build.
- [[a-check-nobody-runs-is-not-a-check]] — why the installed digest, not the build log,
  is the evidence.
