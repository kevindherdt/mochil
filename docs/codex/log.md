# Mochil codex log

> Append-only. Format: `## [YYYY-MM-DD] action | subject`
> Actions: create, ingest, update, lint, archive.

## [2026-12-04] update | gotchas/a-passive-open-is-not-a-reading.md
- The client half is fixed (plugin 1.28.2): a declined position is remembered and not pushed back until the reader
  moves, and the memory is cleared by the next successful push so returning to the declined place still saves. In
  memory only, so a fresh open asks again. Two tests in `internal/web/koreader_plugin/test/run.lua`.
- Corrected the server half too: a first link that is *ahead* of the stored position is progress, not an open, and is
  now recorded (`internal/web/koreader_plugin.go`, `internal/web/koreader_link_rewind_test.go`).

## [2026-12-02] create | codex initialized
- Scaffold: SCHEMA.md, index.md, log.md, architecture/, decisions/, gotchas/, lessons/.
- Seed pages: architecture/overview.md, architecture/reading-state.md,
  architecture/settings-and-modules.md, decisions/legacy-shell-frozen.md,
  gotchas/config-json-duplicates.md, gotchas/changelog-json-fields.md.
- Every claim verified against the cited line at write time.

## [2026-12-02] create | gotchas/state-a-rebuild-replaces.md
- Harvested from commit 6138cd96: the transfer claim and the transcode seek segments.
- One page, both halves; cites the rebuild site, the shared journal and resetTimeline.

## [2026-12-04] create | gotchas/streaming-without-a-write-timeout.md
- Found while auditing the media handlers: no WriteTimeout is what makes long downloads work, and the
  price is a stalled peer holding a download slot or a descriptor until it gives up.
- Page records the guard and its five call sites; `stall_guard.go` is the authority.
- Found via a red `verify / layout-gate` job: Firefox fetched `/login` a second time as an image, the
  second render replaced the CSRF cookie, and every Firefox sign-in died as "expired". Rendering now
  reuses a live bound token; page records the trap and the two-render check `path:line`.

## [2026-12-04] create | gotchas/a-passive-open-is-not-a-reading.md
- Cold read of `796f49ae..HEAD`: a newly seen document digest was linked by title and its position recorded
  unconditionally, so opening a second copy of a book (epub vs kepub, a re-download) rewound it to page one.
- Page records why a first link must not move an existing position, why timestamps cannot tell a reading from
  an open, and the still-open client half. Locked by a Go handler test.

## [2026-12-04] create | gotchas/a-retry-allowance-counts-consecutive-failures.md
- Found by a cold read of `796f49ae..HEAD`: the HLS retry cap added hours earlier never cleared, so
  three recovered blips spent the allowance and the fourth was fatal for the rest of the film.
- Page records why the clearing signal must be `FRAG_LOADED` and not `MANIFEST_PARSED` — the latter
  would restore the unbounded `loadSource` loop the cap exists to stop. Locked by a unit test.

## [2026-12-04] create | gotchas/a-cutover-drops-the-head-tags-nothing-asserts.md
- Found while auditing what Phase 4 still owes: the move to the React app dropped the manifest link, the
  apple-touch-icon and `theme-color` from `web/index.html`, and the manifest itself still called the app
  `BoboBooks` in `name` and `short_name`.
- Page records the two-layer trap — a URL nobody requests passes every server test forever, and the test that
  guarded the manifest checked the content type and display mode but never the name. Both are now asserted.

## 2026-12-04 — a-static-closure-cannot-see-who-loads-a-file

Deleted the retired shell: 45 files and 23 test files, `internal/web/static` 11 MB → 9.8 MB. New page records why the
45-file reference closure was wrong — the Android WebView fetches `hermes-avatar.js` + `hermes-scenes.js` +
`internal/web/static/vendor/avatar/pixi.min.js` at runtime, and `pdf.worker.mjs` is named only by a path assembled in `pdf.js`. Replaced
the census with `scripts/static-consumers.py`, which classifies by consumer and closes over an external consumer's own
dependencies; the same census had also called `hls.light.min.js` dead while `web/src/lib/hls.ts` loaded it.
**2026-12-05 — dependency bumps are made in the source tree, not on the published repo.** Nine Dependabot PRs sat
open on `kevindherdt/mochil`; seven were green, and merging them would have accomplished nothing durable, because
`scripts/publish-public.sh:68` replaces the published tree with `rsync -a --delete` and `git log --grep=dependabot`
showed no PR had ever been merged there. All seven were applied here instead (crypto, setup-java, AGP 9.5.3, the
Gradle 9.9.3 wrapper, robolectric, org.json, kotlinx-serialization, @types/node, codemirror/readium/playwright) and
the nine PRs closed. The two that were red could not go green on their own, so each was fixed at its constraint:
`@playwright/test` moved to 1.65.2 together with `ci.yml`'s image tag (the drift gate compares them, and Dependabot
cannot edit a workflow), and `typescript` stayed at 6.0.3 because `typescript-eslint`'s peer range stops below 7 —
`dependabot.yml` now ignores that major and stops proposing playwright at all, with the reason written beside each
rule. Recorded as [[a-pr-against-the-published-repo-is-reverted]]. Verified: go build/vet/`test -race` (44 packages),
legacy suite 244, tsc, eslint + stylelint + tokens, bundle 195.57 kB of 200, vitest 173, Playwright 18 e2e and 42
visual, Lua 207, and the full Android gate (both flavours' unit tests, both optimized assembles, both lints).

## 2026-12-05 — the repository cleanup audit

A cleanup pass aimed at making the tree publishable found that the export gate had been wrong in
four independent ways, none of which announced itself: it rsynced the working tree instead of
`git ls-files` (24 untracked files shipped, including a built `static/next/`), its credential scan
skipped directories named `test` (a real LAN address shipped through four exports), five
`private_paths` entries matched nothing, and `dirs/` entries were skipped with `|| continue`. All
four are fixed and each was proved by injecting the thing it should catch. Recorded as
[[unverified-export-rules]].

Four shipped files also carried `/mnt/data/...` paths belonging to this machine — a build script's
temp dir, a test fixture's error message, an install doc's volume example and a release script's
output directory. Each now has a portable default, and the export refuses the class outright while
allowing `/mnt/books/`-style device mounts, which are a platform detail rather than a private disk.

`mochil.example.json` ships and had never been decoded; `TestExampleConfigDecodes` now runs the
strict decoder over it, verified by injecting an unknown key. `flake.nix` was rewritten to build
`cmd/mochil` (it named a package that does not exist) and now fails with the real `vendorHash`
rather than the illegal `null`. The 1,609-line remaining-features log, ending in a 0.16.72
APK hash, was archived with the audits it cited.

Verified: go build/vet/gofmt, 44 packages, Lua 207, module sizes, web build and size budget (4.43 kB
headroom), export 2,643 files / 31M clean, 24,008 history objects with no credential material.

The gate's lessons turned out to be half of a larger one: two signals elsewhere reported a pass
without having run. A Gradle invocation wrapped in `timeout 900 … | tail -6` printed `exit code 0`
because the pipeline's status came from `tail` while `timeout` had killed the daemon at 900 s; and a
JUnit report timestamped 02:05 was cited hours later as support for an 11:58 run. Both are now in
[[unverified-export-rules]]: the artefact has to be the one the command produced, and a command has
to be able to say no. Re-established the honest way — Gradle to a log with `EXIT=$?`, the old report
moved aside and the new one timestamp-checked (6/6 at 12:00:05) — then the Android fixture swapped
to `8.8.8.8` to watch it fail (`EXIT=1`, `failures="1"`) before restoring it.

Last, the one exemption left in the export — the script skipping itself, because it must name the
pattern it searches for. That was the same shape as the class exemptions that hid the earlier leaks,
so it is bounded now rather than trusted: the scan re-reads the script and refuses unless the pattern
appears exactly once, on the `path_re` assignment. A comment quoting a private path fails, a second
assignment fails, and the marker word an earlier draft used to license extra lines is gone — a marker
anyone can copy is not a bound. The credential and address rules turned out not to need their
self-exemption at all; their regexes escape the dots.

Then the prose. Three documents had drifted from the code and nothing noticed, because a document
cannot fail: `DEBIAN_INCUS.md` told readers to install a unit file that was archived in `9238cd7a`
(it pointed at a binary this repository has never produced), `PLAYLIST_CONDITIONAL_WRITES.md` still
said Android adoption was pending and nothing deployed when `MusicPlaylistClient` had been sending
`If-Match` for weeks, and `android/README.md` — which ships — linked the Android roadmap under
`docs/`, which does not ship, since `docs/` is private except three whitelisted files. A scan for `docs/*.md`
paths named from shipping files finds all 28 such pointers; these three were the ones that mislead a
reader rather than a maintainer. All fixed, and the drift check is described in
[[unverified-export-rules]] alongside the gate lessons.

Verified after the doc fixes: build, vet, gofmt clean, 44 packages, module sizes, `docs/codex` lint
0 findings, and at-HEAD export 2,643 files / 31M clean with `REAL_EXIT=0` (two injections refused,
one clean run accepted, so the new guard bites both ways). Also re-ran the CI trap — `go test
./internal/web/` with `internal/web/static/next/` moved aside passes, as CI requires.

**2026-12-05 — hermes-home reads its token from the profile's .env.** The Home Assistant helper died
under a profile that does hold `HASS_TOKEN`, because the gateway strips the secrets it consumes from
an MCP child's environment and a non-resolving `${VAR}` entry is dropped silently. `from_env()` now
falls back to `$HERMES_HOME/.env` (then `.env.local`) from `tools/hermes-home/home.py:233`, keeping
`os.environ` first, so a real variable still wins. Recorded in
[[a-tool-cannot-read-a-secret-the-gateway-keeps]]; `unittest` suite 11/11.

**2026-12-05 — the router is one switch, and its order is the policy.** Added
[[request-flow]]: the three gates every request pays before matching
(`internal/web/router.go:12`, `:15`, `:19`), and the fact that login and pairing are
matched *before* the `/api/android/v1/` catch-all (`:244`, `:246` vs `:252`), so a new
Android endpoint added below it is silently unreachable. Also recorded that `default`
(`:281`) is the SPA, not a 404, which is why a route can work in-app and die on reload.
First Mermaid diagram in the codex; index counter corrected from 13 to 17 — it had
drifted two pages behind the tree. Lint 0 findings.

**2026-12-05 — the served APK had drifted ten versions, and the check existed.** Added
[[a-check-nobody-runs-is-not-a-check]]: `scripts/check-android-apk.sh` detects a mount
pointing at an old build in one line and had no caller, so the dev box served 0.2.1 while
advertising 0.2.11 with every gate green. The `sources` cite the mount line and the two
version files that have to agree. Same page names the codex hook's matching defect — it
printed "skipping" on every commit because the linter path was never configured. Both are
now in the path people walk: the hook defaults to git config, and AGENTS.md gives the
deploy order. Index 18 pages.

**2026-12-06 — a decorative line took 501 px from the track title.** Added
[[a-decorative-sibling-takes-space]]: the mini player's progress hairline was a flex child
of the open button, so the text column shrank to 119 px of a 664 px bar and every track
name was ellipsised with two thirds of the row empty — reported as "playing a song shows
like this instead of the actual song". Out-of-flow line, `flex: 1` + `min-width: 0` on the
text column, and an e2e test that measures the column instead of trusting a screenshot.
Index 19 pages.

## 2026-12-06 — the sign-in checkbox was 4px off its column

`login.css` aligned the username, password, submit button and checkbox on one left edge.
They were not: Chrome's UA stylesheet gives `input[type=checkbox]` `margin:3px 3px 3px 4px`,
so the box sat at x=552 while everything else started at 548. No rule in the repository
sets that margin, so reading the stylesheet said the layout was correct — measuring
`getBoundingClientRect().left` for every control in the column is what found it. The same
trap applies to a hand-drawn checkbox, because `-webkit-appearance:none` does not drop the
UA margin. Page `ua-stylesheet-sets-a-checkbox-margin`; the input border also moved from
2.98:1 to over 3:1 with `color-mix(... 86%, ...)` across all seven palettes. Index 20 pages.

## 2026-12-08 — a rail with a card width of its own
- Discover's rail carried its own 148dp card width while the library grid asked `GridCells.Adaptive(136.dp)`, so one book
  was two sizes depending on the shelf. The numbers are now single-sourced in `ui/PublicationItems.kt:123-125` and the rail
  calls `railCardWidth()` (`:135-137`), which is `GridCells.Adaptive`'s column count less one gap per column and a 16dp
  peek — the web's own `(100% - N * gap - peek) / N` from `web/src/ui/Rail.module.css:18-25`. Page
  `docs/codex/gotchas/a-rail-derives-its-width-from-the-grid.md`; `discover-rail-tide-dark.png` re-recorded. Index 21 pages.

## 2026-12-08 — a test waits for what it reads
- Two suites went red on the runner and green locally, both for the same reason: `web/tests/theme/account-and-order.test.tsx`
  waited on the provider's state and then read the `data-palette` attribute an effect writes after the commit
  (`web/src/features/theme/ThemeContext.tsx:124-127`), and `LibraryStatusFilterTest.kt:85-90` waited on any request
  carrying the search word before taking `single { "limit=60" }` out of a list the tab probes had not yet filled. Waiting
  for the tighter condition and reading it — both assertions in one `waitFor`, the page request then the page request —
  fixed both; no assertion was loosened. The failing case's own duration (31 ms, against a 1 s `waitFor`) is what proved
  it was scheduling and not behaviour. Page `docs/codex/gotchas/a-test-waits-for-what-it-reads.md`; main after the second
  fix, edge run all green. Index 22 pages.

## 2026-12-09 — a poll failure is not a pairing failure
- Quick Connect ended the pairing on the first `IOException` from its five-second poll, which on a phone is
  the poll that runs while the user is in *another* app approving the code — and a phone that restricts this
  app's background data answers a blocked lookup with `UnknownHostException`, i.e. "the name does not resolve".
  `JellyfinQuickConnectPoller.kt` now retries `Unreachable` for 24 polls (two minutes at 5 s) and says it is still
  trying, leaves every answer (`QuickConnectDisabled`, `Auth`, `BadResponse`) fatal, never retries the exchange
  (the server consumes the secret as it answers), and turns a scheme-less address into a sentence instead of an
  exception out of the flow. Locked by `JellyfinQuickConnectPollerTest` (a blip then a healthy poll completes with
  the same code; a server that never answers stops after the allowance). Page
  `docs/codex/gotchas/a-poll-failure-is-not-a-pairing-failure.md`. Index 23 pages.

## 2026-12-09 — a second writer drops the device rows
- Two refreshes wrote the Android rail and only one composed this device's `jellyfin:*` rows: the library summary
  refresh on every `ON_RESUME` assigned the server's list straight into `allLibraries`, so a return from the player
  emptied the rail until the app restarted, and a first sign-in refreshed the registry with nothing listening.
  `VideoLibraries.afterSummaries`/`recompose` now fold the device rows back in through the same compose step a cold
  start uses, `DeviceLibraryEvents` lets the registry tell the shelf a connection changed (good answer and `forget`
  only), and `navigation.saveLibraries` still stores the server's list alone. Locked by five `VideoLibrariesTest`
  cases and `JellyfinLibraryRegistryTest`. Page `docs/codex/gotchas/a-second-writer-drops-the-device-rows.md`.
  Index 24 pages.
- Two consequences of the same tick came out of review. The network refresh wrote a shelf composed *before* its call,
  so a sign-in that landed in between was lost for good — its tick had already been consumed — and `refreshInto` now
  composes at the moment it writes. And a sign-out that took the selected row off the rail left the fallback library
  selected with nothing loading it, because every tap path early-returns on an unchanged id: the collector now loads
  the replacement itself, like `setLibraryVisible`. Locked by `DeviceLibrarySignOutTest` (RED without the load) and
  the four `refreshInto` cases in `VideoLibrariesTest`.

## 2026-12-09 — a debug APK cannot install over the emulator
- The TV emulator runs the release-key build, so `assembleDirectDebug` is rejected with
  `INSTALL_FAILED_UPDATE_INCOMPATIBLE` and the obvious workaround (uninstall) destroys the Jellyfin connection
  under test. Build `:app:assembleDirectOptimized`, compare `apksigner verify --print-certs` digests with the
  installed app, then `install -r`. Page `docs/codex/gotchas/a-debug-apk-cannot-install-over-the-emulator.md`.
  Index 26 pages.
## 2026-12-09 — a Jellyfin rail entry is a server, not a catalog
- AIOStreams puts one Jellyfin library per catalog, so Mochil's rail grew one entry per catalog and drowned the real
  libraries. A server is now one rail entry (`jellyfin:<connection>`, named after the connection) whose views are rows
  grouped by the server's own `CollectionType`; catalogs keep `jellyfin:<connection>:<view>` so `ParentId` is unchanged,
  `rememberTvVideoRows` expands a server back into one Home row per catalog, and `VideoViewModel.open` records an empty
  state for a connection id instead of asking for items. Locked by `JellyfinCatalogSectionsTest`,
  `JellyfinLibraryDirectoryTest`, `JellyfinCatalogRowsTest`, `VideoLibrariesTest`. Page
  `docs/codex/gotchas/a-jellyfin-rail-entry-is-a-server.md`. Index 24 pages.
## [2026-12-09] update | gotchas/config-json-duplicates.md
- The page cited the live config file by its `config/` path, but that directory is gitignored apart from
  `config/.gitkeep` (`.gitignore:6`), so the citation could never resolve in a worktree or a clone and the
  pre-commit hook refused every commit that staged the codex. The page now cites the tracked wiring that makes
  the file live (`compose.yaml:22`, the two mounts at `compose.yaml:43-44`, `deployment/bootstrap.json`) and says
  plainly that the file itself cannot be cited. Codex lint is green in a clean worktree, and a page that cites a
  path that is genuinely missing still fails it — the rule was right, the citation was wrong.

## [2026-12-10] create | gotchas/tv-media-keys-do-nothing-while-the-app-is-in-front.md
- The trap: a `MediaSession` answers the remote's transport keys only while the app is backgrounded. In front, the
  Activity receives them, and the app had no handler, so `dumpsys media_session` stayed byte-identical through
  `PLAY_PAUSE`, `PLAY`, `PAUSE` and `STOP` on `emulator-5554`.
- Page records the root handler (`TvMediaKeys.kt:53`, mounted at `TvConnectedApp.kt:139`), the keycode table, and the
  two rules that make it work — consume the release as well as the press, and ignore repeats.
- Also the other half: the corner dock's buttons had their names on the glyph, not the button (`TvControls.kt:179`),
  and the X that stops playback was labelled "Close player" (`TvPlaybackDock.kt:81`). The remote's way in is the
  "Now playing" rail row (`TvNavRail.kt:246`).
## [2026-12-10] create | gotchas/a-measured-size-fed-back-never-settles.md
- The TV corner had three absolute placements and collided at 4K; giving it one owner worked until the library header
  started padding itself by the cluster's `onSizeChanged` width — header width fed cluster width fed the header inset,
  and the composition never reached idle.
- The page records the signature (a Robolectric run that hangs with no test-results XML, i.e. it reads as a Gradle
  daemon problem), the rule (a parent reserves a constant, never a measurement), and the two neighbouring traps in the
  same component: contribute during composition when a `FocusRequester` must be attached, and keep a reader-writable
  contribution map behind a revision counter. Locked by `TvTopRightChromeTest` (`android/…/ui/TvTopRightChromeTest.kt`)
  and the recorded golden `tv-corner-cluster-cinema.png`. Index 25 pages.
