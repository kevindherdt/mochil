---
title: Mochil codex index
created: 2026-12-02
updated: 2026-12-10
type: index
tags: [project]
sources: []
---

# Mochil codex index

Read this before exploring an unfamiliar area, then the 2–3 pages it names.
Conventions in `SCHEMA.md`. Orientation, gates and deploy stay in `AGENTS.md`.

**Total pages:** 25 · **Last updated:** 2026-12-10

## Architecture

- [[overview]] — the process, the two shells, the two device namespaces, where state lives.
- [[request-flow]] — one `switch` is the whole router; gate order and the four Android arms.
- [[reading-state]] — one `ListContinue` decision serves all three clients; atomic writes everywhere.
- [[settings-and-modules]] — module gating answers 503; display-only settings fields must be dropped before saving.

## Decisions

- [[legacy-shell-frozen]] — why the old UI only takes data-loss/security fixes until cutover.

## Gotchas

- [[a-check-nobody-runs-is-not-a-check]] — the served APK drifted 10 versions behind because its checking script had no caller.
- [[a-passive-open-is-not-a-reading]] — the first sync of a second copy of a book is an open, not a read; the stored position wins.
- [[a-tool-cannot-read-a-secret-the-gateway-keeps]] — an MCP child gets no `HASS_TOKEN`; read the profile's `.env`, named by `HERMES_HOME`.
- [[config-json-duplicates]] — the live config is the repo one; the copy in the data volume is a leftover.
- [[changelog-json-fields]] — there is no `added` key, and Go drops unknown fields silently.
- [[state-a-rebuild-replaces]] — a settings save builds a new server; a guard kept on it is a guard the rebuild loses.
- [[streaming-without-a-write-timeout]] — no global WriteTimeout, so long transfers need a per-write deadline or a stalled peer holds the slot.
- [[a-csrf-token-must-survive-a-second-render]] — Firefox re-fetches the page as an image; minting per render bricks the form.
- [[a-retry-allowance-counts-consecutive-failures]] — a bounded retry must clear on real progress (`FRAG_LOADED`), not on a parsed manifest.
- [[a-second-writer-drops-the-device-rows]] — a resume that wrote only the server's list emptied the rail of its `jellyfin:*` rows until a restart.
- [[a-poll-failure-is-not-a-pairing-failure]] — Quick Connect's poll runs while the user is in another app; one unanswered poll must not throw the code away.
- [[a-debug-apk-cannot-install-over-the-emulator]] — the emulator runs the release-key build; a debug APK fails the signature check, and uninstalling to get past it loses the Jellyfin connection.
- [[a-jellyfin-rail-entry-is-a-server]] — a Jellyfin rail id is a connection, not a catalog; Home and the item query need the two id shapes kept apart.
- [[a-cutover-drops-the-head-tags-nothing-asserts]] — a document move silently loses the `<head>`; diff it tag by tag and assert manifest *contents*, not just that it is served.
- [[a-static-closure-cannot-see-who-loads-a-file]] — deleting legacy assets on a reference walk misses code-built paths and external clients (Android WebView); classify by consumer instead.
- [[a-decorative-sibling-takes-space]] — a full-bleed progress line as a flex child took 501 of the mini player's 664 px and truncated every track name; clip-proof it with geometry, not a screenshot.
- [[a-rail-derives-its-width-from-the-grid]] — a rail with a card width of its own drifts from the grid; one number and a function, and `N` gutters or the peek cancels.
- [[a-measured-size-fed-back-never-settles]] — a screen that pads itself by its child's measured width never reaches idle; reserve a constant, and the hang looks like a broken Gradle daemon.
- [[a-test-waits-for-what-it-reads]] — a test that waits on a loose condition and reads a tighter one is a coin flip; wait for the attribute, not the state beside it.
- [[a-pr-against-the-published-repo-is-reverted]] — `publish-public.sh` replaces the tree with `rsync --delete`; make dependency bumps in the source tree, or the next export reverts them.
- [[ua-stylesheet-sets-a-checkbox-margin]] — Chrome's UA rule puts a checkbox 4px inside the column; the offset is in no stylesheet.
- [[unverified-export-rules]] — an export rule that has never been seen to fail is indistinguishable from one that never runs; inject the leak and watch it refuse.
- [[tv-media-keys-do-nothing-while-the-app-is-in-front]] — the platform gives transport keys to the Activity in front, not the session; answer them at the root and consume the release too.
