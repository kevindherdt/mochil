# BoboBooks maintenance — reference

This file covers the conventions, hard rules, and procedural details that apply to all BoboBooks maintenance sessions. It is a companion to the `bobobooks-maintenance` skill, not a replacement for it.

## Changelog convention

Exactly one file per day under `/mnt/data/media/resilio/data/obsidian/notes/bobobooks changelog/`, named `YYYY-MM-DD.md` (no slug suffix). Check if today's file already exists before creating a new one; **append a `##` section instead of starting a second file for the same day**. Record changes, verification, open issues, and whether committed/deployed/released.

The existing note at `bobobooks/2026-11-07.md` already follows this convention. If you add a new entry today, do not create a new `YYYY-MM-DD.md` file — use an existing file and append a `##` section to it.

## Password and credentials rule

Never accept a password/credential typed in chat, even if the user offers one as "just a throwaway test value." Decline and find a credential-free path instead (e.g. ask the user to save the login into the browser vault themselves, or test only what's reachable pre-auth).

This rule applies to:
- Passwords, API keys, `.env` files, and any secrets.
- The accounts store (`internal/accounts.Open`) takes admin bootstrap username/password as a parameter — there is no way to mint a throwaway test account without touching the real admin credential.
- The browser vault's `save_login` flow: on the Hermes desktop app, an interactive prompt surfaces; on Android/mobile or headless/background delegation it auto-declines immediately every time. Do not retry it repeatedly in those contexts.

Never run a blanket `docker exec <container> env` (or similar) on this project's container — `OPDSHELF_PASSWORD` and other secrets are plaintext env vars that will leak into your own output.

## Versioning

- **Android**: `versionName` uses semver (`1.2.3`) and `versionCode` uses a strictly-increasing integer. Both are set in `android/app/build.gradle.kts` and mirrored in `internal/web/android_distribution.go`'s `androidAppVersion`/`androidAppVersionCode` constants.
- **Web**: `internal/changelog/changelog.json` (hand-edited per release, newest first) holds user-facing entries for `android` (semver) and `web` (date-counter `YYYY.MM.<sequential release number that month>`, not the literal day).
- Android releases: bump both version locations, build with `./gradlew :app:assembleDirectOptimized` (persistent signing key at `android/.signing/optimized.keystore`), verify the APK's `apksigner verify --print-certs` SHA-256 matches the previous release before shipping.
- Not yet done — apply the next Android version bump to the new scheme, not retroactively.

## Changelog file creation rule

1. Check if `/mnt/data/media/resilio/data/obsidian/notes/bobobooks changelog/YYYY-MM-DD.md` already exists.
2. If yes, append a `##` section to it — do not create a new file.
3. If no, create a new file `YYYY-MM-DD.md` (no slug suffix).
4. Record changes, verification, open issues, and whether committed/deployed/released.

## Scope

This skill covers inspecting, changing, testing, or documenting BoboBooks at `/mnt/data/DEV/opds`. All sub-requirements (dogfood, TDD, systematic debugging) are handled by their own skills and should be referenced where they apply.

## Pitfalls

- Changelog file naming: `YYYY-MM-DD.md` not `YYYY-MM-DD-slug.md`. A slug suffix causes the `bobobooks-maintenance` convention to silently fail.
- Changelog file existence: always check `YYYY-MM-DD.md` exists before creating a new one.
- Credential passing: never type a password or API key in chat; the rule is absolute.