# Mochil

Self-hosted OPDS book/audiobook/video server with a web UI, an Android app and a
KOReader plugin. Go module `mochil`, Go 1.26. The `OPDSHELF_*` environment variables and the
`urn:opdshelf:*` feed ids are still read/produced on purpose: the first keeps old installs working,
the second is client-visible identity. Everything a person reads says Mochil.

## Code graph first (code-review-graph)

Before grepping or reading files to answer "what calls X", "what breaks if I change X" or "what must I read for this diff", use the graph. The `crg` wrapper (`/root/.local/bin/crg`) prints compact text instead of JSON, so it costs less than the grep it replaces:

```
crg find <text>            # where is it
crg callers <sym>          # who calls it (tests flagged)
crg callees <sym>          # what it calls
crg tests <sym>            # what covers it
crg importers <file>       # who imports it
crg impact <file>...       # blast radius before editing
crg map <file>             # entities in one file, instead of reading it whole
```

One graph answer replaces many file reads. Matches are name-based, so treat them as candidates and confirm the one or two that matter with a single read. Use grep directly only for exact strings (log text, CSS classes, config keys). If the graph reports it is stale, run `code-review-graph update --brief`. The MCP tools (`mcp__code_review_graph__*`) return the same data as larger JSON and sit behind the tool bridge; prefer `crg`.

## UI rewrite in progress — read this before touching any UI

The web UI is being rebuilt in TypeScript + React on one generated design system, and the Android apps are being
aligned to the same tokens. **Master plan: `docs/rewrite-plan.md`. Live tracker and the next action:
`docs/rewrite-progress.md`.** Visual spec: `docs/ui-overhaul-plan.md` and the mock-ups. Until cutover, the legacy UI in
`internal/web/static/` is frozen to real bug fixes (data loss, security, blocking); polish belongs in the new app at
`/next/`. Screens own no layout, nothing uses a raw colour or size, and nothing is "done" without the evidence rule in
plan §0.

## Layout

The React app (`web/`, built into `internal/web/static/next/`) is served from `/` since the 23 Nov 2026 cutover; the
retired legacy shell is at `/legacy`, and `/next/…` 308s to the new path. The reader, pairing and login stay server pages.

| Path | What lives there |
|---|---|
| `cmd/mochil` | server entrypoint |
| `internal/` | Go packages — `web`, `audio`, `video`, `reading`, `catalog`, `wiki`, `document`, `koreader*`, `bookstats`, `narration`, … |
| `internal/web/static` | web UI (vanilla JS/CSS, e-ink aware) |
| `internal/web/koreader_plugin` | KOReader Lua plugin: `core.lua`, `main.lua`, `test/run.lua` |
| `android/` | Kotlin app; flavors `direct`/`store`, build types `debug`/`optimized`/`release` |
| `config/config.json` | server config, read at startup |
| `compose*.yaml` | deployment (`compose.yaml`, `.override`, `.narration`, `.calibre`) |
| `scripts/` | `check-module-sizes.sh`, install/smoke helpers |
| `hindsight/` | Hindsight memory stack (separate compose project) |

## Knowledge codex

`docs/codex/` holds compiled knowledge about this codebase — architecture, decisions
and traps — where every claim about code cites `path:line`. This file keeps the hand-curated
gates, deploy recipe and top traps; the codex is where findings go, which is what the note at
the end of this file asks for. Read `docs/codex/index.md` before exploring an unfamiliar area,
then the 2–3 pages it names.

After a non-trivial fix: if it taught something durable — a trap, a reason a design won, an
invariant — write or update **one** page plus its index line, and append a line to
`docs/codex/log.md`. Cite `path:line`. Procedures go to a skill, not here. Never mass-update
codex pages mid-task.

Lint, also wired as a pre-commit hook on staged `docs/codex/**`:

```sh
python3 "/mnt/data/media/resilio/data/obsidian/agent/Wiki/_tools/wiki_lint.py" docs/codex --codex --repo .
```

## Gates — run before claiming anything is done

From `.github/workflows/ci.yml`:

**Go tests must pass with `internal/web/static/next/` absent.** CI clones the repo and runs `go test ./...` without
building the frontend, so a test that expects the app to answer at `/` fails there and nowhere locally. The build
directory is gitignored; check by moving it aside (`mv internal/web/static/next /tmp/x && go test ./internal/web/
-run Test... && mv /tmp/x internal/web/static/next`).

The legacy JS suite (`npm run test:frontend`, 1 388 tests via `node --test`) is part of this and nothing else runs it —
it is not the `web/` vitest suite. Two reader-settings tests sat broken for two days after that sheet was regrouped from
five tabs to three, because no local gate ran them.

```sh
go test -race ./...
go vet ./...
./scripts/check-module-sizes.sh
lua5.4 internal/web/koreader_plugin/test/run.lua        # Lua plugin suite (~176 tests)
cd android && ./gradlew testDirectDebugUnitTest testStoreDebugUnitTest \
    assembleDirectOptimized assembleStoreOptimized \
    lintDirectOptimized lintStoreOptimized
```

`go build ./...` and `gofmt -l` on touched files are cheap and worth adding. A
failing gate is the answer — do not report success from a plausible-looking diff.

**Run Android Gradle through `scripts/android.sh`, never bare `./gradlew`.** This
box also serves the library and hosts the gateway, and a default-priority build
has starved both: an R8 run held ~80 MB/s of reads and load above 200 for half an
hour while the container and the agent stopped answering. The wrapper runs Gradle
at low priority, in the idle I/O class, with one worker and a 400% CPU quota (six
of twelve cores) inside a systemd scope, so a build is a background job instead
of an outage. Keep `org.gradle.workers.max=1` and `org.gradle.priority=low` in
`android/gradle.properties` for the same reason, and do not run the frontend
suite alongside a Gradle build — that pair is what wedged it the first time.

## The CI loop, now that `gh` is authenticated here

`gh` is logged in as kevindherdt with `repo`, `workflow`, `read:org` and `gist`. Use it instead of
asking anyone to paste logs:

- `gh run list -L 6` — what is queued/running/red. `gh run view <id> --json jobs --jq ...` for per-job
  status; a run's logs only become readable with `--log-failed`/`--job <job-id> --log` **after the run
  completes**, so poll `gh run view <id>` rather than assuming the log is missing.
- Order of work: read the failing step → reproduce in a **pristine clone of the export**
  (`/mnt/data/DEV/mochil`), never in this tree → fix here → `scripts/export-public.sh --gates --git` →
  push `main` → report → and move the release tag only when asked. An unattended loop that re-tags on
  its own already shipped two bad states today.
- Workflow-only fixes can be checked locally first with `act -j server` / `act -j frontend`
  (`-P ubuntu-latest=catthehacker/ubuntu:act-latest`). act's Android image differs from the real
  runner, so `-j android` there proves nothing.
- The android job is verification only and never gates the image: the Release workflow is
  `verify → binaries → container`. A red android job means the app, not the release.

## Deploy

```sh
MOCHIL_VERSION=$(cat VERSION) MOCHIL_COMMIT=$(git rev-parse --short HEAD) \
  docker compose -f compose.yaml -f compose.override.yaml -f compose.narration.yaml up -d --build

# The two variables are not optional: without them the binary reports "local" and the About panel can no longer
# tell one build from another, which is the whole point of it. Check with: curl -s http://127.0.0.1:8099/about
```

Host port `8099` → container `8080`. Verify with `docker inspect` health plus
`curl -fsS http://127.0.0.1:8099/healthz`. Add `-f compose.calibre.yaml` only for
Calibre-backed libraries.

**Deploy targets.** The dev instance above (`http://192.168.50.13:8099`, container `opds-mochil-1`, volume
`opds_mochil-data`) is the one agents deploy to and the one Kevin looks at; its test login is the browser-vault entry
"mochil local account". Production (`https://mochil.kdhmedia.net`) stays on its pinned image until Kevin approves a
release, and this tree is never pushed anywhere (its history holds an old plaintext key) — the public mirror only
receives `scripts/publish-public.sh` output. An agent on a card blocks for input rather than doing either.

## Gotchas that cost real time

- **Accounts and reading state live under the cache directory**, not `config/`: with
  `cache_directory=/data/catalogs` they are `/data/catalogs/accounts.json` and
  `/data/catalogs/reading-state.json`. Backing up only `config/` loses every account and
  paired device.
- **Gate the export, not just the dev tree.** `scripts/export-public.sh` ships an allowlist, so a
  file present here can be absent there (`check-store-readiness.sh` needs `.dockerignore`), and
  the public CI then fails while every local gate passes. Before pushing an export, run
  `npm ci && npm run test:frontend && ./scripts/check-store-readiness.sh` **inside the export**.
- **The image default CMD is managed-config mode** (`-config /config/config.json` seeded from
  the baked-in `/bootstrap/config.json`). Without a managed config the settings API answers
  501 and nothing can be saved; `-library`/`-cache` are the flag-only single-folder mode.

1. **Two `config.json` files.** `config/config.json` in the repo is the live one
   (bind-mounted). `/data/config.json` inside the volume is a stale leftover —
   editing it changes nothing. Several `config.json.before-*` backups also sit in
   `config/`; they are history, not inputs.
2. **Client route namespaces are separate and Bearer-gated:**
   `/api/android/v1/...` and `/api/koreader/v1/...`. Browser-facing catalog/OPDS
   uses session cookies or Basic auth via `session_auth.go`'s `wrap()`. New
   device endpoints belong in the client's namespace — never point a device at a
   generic browser field with the wrong auth layer.
3. **Plugin version must match in two places:** `internal/web/koreader_plugin/core.lua`
   (`Mochil.release`) and `internal/web/koreader_plugin_package.go`
   (`koReaderPluginVersion`). A mismatch makes the plugin's self-update loop.
4. **`internal/changelog/changelog.json` field names** are `component`, `version`,
   `date`, `new`, `fixed`, `performance`, `changes`, `tv`. There is no `added`
   key — Go's decoder drops unknown fields silently, so `"added"` bullets vanish
   without an error. Use `new`.
5. **Android signing gates the build types:** `optimized`/`release` variants only
   exist when signing is configured; artifacts land in `artifacts/releases/`.
6. **Persisted state is written atomically** — temp file → `Sync()` → `os.Rename`
   (see `internal/reading/store.go`, `internal/video/progress.go`,
   `internal/audio/progress.go`, `bookstats`/`bookcheck`/`filefacts`). Follow the
   same pattern; an in-place `WriteFile` loses data on crash.
7. **e-ink CSS:** hardcoded `box-shadow` values bypass design tokens and smear on
   e-ink panels. Use the tokens; see the `mochil-eink-ui` skill for the
   conventions.

## Deploy: `up -d` vs `up -d --build`

A new APK file under `artifacts/releases/` is served through a mount, so repointing
`compose.override.yaml` and running `up -d` is enough — **but only if the Go binary does not change**.
The version the app is offered (`/api/android/v1/app`) comes from `internal/web/android_distribution.go`
compiled into the binary, so a version bump shipped with plain `up -d` serves the new APK while still
advertising the old versionCode, and every client correctly decides there is nothing to update.

An Android release bumps **two** files, and forgetting the second is silent: `android_distribution.go`
is what the server advertises, `android/app/build.gradle.kts` (`versionCode`/`versionName`) is what is
*inside* the APK. Bump only the first and the freshly built APK still installs as the old version, so
a device that checks and installs sees no change. Verify the artifact, not the build log:
`aapt2 dump badging <apk> | head -1` must show the new code and name. `TestAndroidAppInfoMatchesTheAppThatIsActuallyBuilt`
now fails the gate when the two disagree.

### Publishing the APK to GitHub

Use `scripts/publish-public.sh` (optionally `--tag <version>`), not `export-public.sh` by hand.
`export-public.sh` refuses an existing destination, and moving the old tree aside each time leaves
`mochil-prev*` copies that pile up — one afternoon of releases produced fifty directories and 2.7 GB.
`publish-public.sh` exports to a scratch path and swaps it into place, so exactly one export exists
and a failed export leaves the published tree alone.

**Android builds are signed in CI now.** The key lives at `android/.signing/release.keystore` with its
passphrase in `android/.signing/release.env` (both gitignored, 0600), and the same key is in repository
secrets as `MOCHIL_KEYSTORE_BASE64` / `MOCHIL_KEYSTORE_PASSWORD` / `MOCHIL_KEY_ALIAS` /
`MOCHIL_KEY_PASSWORD`. The release workflow builds, signs and attaches `mochil-android.apk` by itself,
so no release needs a hand-carried APK. `scripts/android.sh` sources `release.env` when present, so a
local build is signed with the same key and either installs over the other.

This key replaced the old debug-alias keystore (`optimized.keystore`, password `android`) and cannot be
reverted without breaking every existing install, so treat it as permanent: back it up somewhere
outside the repository, and never let it reach the export. Two rules keep the download link stable:

- The asset is always named **`mochil-android.apk`**, never the version, so
  `releases/latest/download/mochil-android.apk` is a permanent URL. Attach it under that name and
  keep `SHA256SUMS` in step (the hash must match the attached bytes).
- Attach it to **every** release, including web-only ones — `latest/` follows the newest release, so
  a release without the APK silently breaks that URL. The CDN can also serve its earlier 404 for a
  few minutes after the upload: verify with a cache-busting query, not the bare URL.
- Upload **after** the Release workflow finishes. `gh release upload` immediately after pushing the
  tag races the workflow that creates the release object and fails with `release not found`.

Any change under `internal/` needs `up -d --build`. Verify the *binary*, not just the mount:
`docker exec opds-mochil-1 grep -ac "<new version>" /mochil` must be non-zero.

### The APK the box serves is checked after every deploy

`./scripts/check-android-apk.sh` reads the mount out of `compose.override.yaml`, dumps the badging of
the file it points at, and fails when its `versionName` is not this release's `VERSION`. Run it after
`up -d`, and after repointing the mount: it is the only thing that looks at the bytes a phone would
actually download.

Nothing ran it, so the dev box served a 0.2.1 APK while advertising 0.2.11 — for dozens of releases,
with every other gate green, because the mount is a one-line edit nobody diffs against `VERSION`. The
script existed the whole time and had no caller. A check that is not in a path people walk is not a
check.

Order that works: tag → Release workflow builds and signs the APK → download the released
`mochil-android.apk` → put it in `artifacts/releases/` → repoint the mount → `up -d` →
`./scripts/check-android-apk.sh`. Building it locally first also works; the released asset is
preferred because it is the exact file users get.

## First run and the open-library switch

A server with no credentials in the environment has **no account store** and serves `/setup` only:
`GET /` 303s there, and everything else follows. Posting the form creates the administrator in
`<dir of ReadingState>/accounts.json` and the install becomes an ordinary sign-in from then on.
`OPDSHELF_ALLOW_OPEN=1` (or `MultiConfig.AllowOpen`) restores the old behaviour — the library with no
sign-in — for installs deliberately behind their own proxy.

Two things that bit during this change, worth not repeating:
- **Do not open an empty account store just to have one.** `m.accounts != nil` is treated as "an
  account exists" by the device-token guard (a missing identity reads as a disabled account, 401) and
  by administrator checks (403). A fresh install therefore keeps `accounts` nil and remembers only
  where the file *will* go (`firstRunAccountsPath`).
- **Tests that exercise HTTP, not the door, need `AllowOpen: true`** in their `MultiConfig`, or
  `t.Setenv("MOCHIL_ALLOW_OPEN", "1")` for the `cmd/mochil` ones. The three setup tests in
  `setup_test.go` deliberately do not.

`scripts/install-smoke.sh` is the contract this all serves: a fresh install asks for its first
account, keeps it across a restart, and never serves the library unauthenticated.

## Clients — what each surface already has

Check this before "adding" a feature to a client. Two of the three already had reading status
long before the KOReader plugin did, and the wasted round-trip came from grepping only the Lua.

| Capability | Web | Android | KOReader |
|---|---|---|---|
| Set reading status (reading / read / on hold / dropped / unread) | yes — `book-status.js` → `POST /api/reading/<lib>/<book>/status` | yes — `ReadingStatus.kt` | yes — book dialog "Set status…" → `PUT /api/koreader/v1/status/<lib>/<book>` |
| Parked shelf (on hold + dropped) | via the reading lists | yes — `DashboardClient.held()` → `/api/android/v1/reading?held=true` | yes — Library → "On hold and dropped" → `/api/koreader/v1/continue?held=true` |
| Continue shelf rule (started, not finished/dismissed/parked, newest first) | yes | yes | yes |
| Download queue with progress | n/a | yes — `LibraryViewModel.queueBook()` (sequential, `DownloadQueue.kt` helpers), banner via `OpeningBanner`; no separate queue screen yet | yes — `queueBook()` → one at a time, byte progress from `book.size`, failed item does not stop the queue |
| Next volume of a series in the dialog | n/a | n/a | yes — `GET /api/koreader/v1/series/<lib>/<book>` → `seriesNeighbours()`, row shown only for books with a series |
| Reading statistics | server `/api/koreader/v1/stats` | reader chrome + stats panel | plugin menu "Reading statistics" |
| Book cover in the dialog | n/a | n/a | yes — `coverFile()` caches under `<downloads>/covers/`, `bookDialogWidget()` draws it, `ButtonDialog` is the fallback |

All three continue lists share ONE server decision — `reading.ListContinue` — so a rule change
lands everywhere at once. Do not re-implement the filter per client.

Reading status is not just a label: `on_hold` and `dropped` also set `Dismissed`, and `reading`
bumps a zero fraction to 0.001 so an unopened book counts as started. A book with `Fraction == 0`
is "opened to look", not "being read".

## This file is hand-written — do not let a tool regenerate it

Skills and tools sometimes offer to "update AGENTS.md" with what they just learned (the Android `testing-setup` skill
does, for instance). This file is curated by hand: the gates, traps and deploy recipe here are the ones that have
actually cost time, and an auto-generated section buries them. Write findings to `docs/` instead and add a one-line
pointer here if it matters.

## Conventions

- One **devlog** note per day of work under
  `Projects/Mochil/Devlog/YYYY-MM/YYYY-MM-DD.md` in the Obsidian vault. That is the engineering log: what
  changed, how it was verified, what is still open. The **changelog** is the versioned, user-facing history in
  this repo — `CHANGELOG.md` and `internal/changelog/changelog.json` — and its entries are written once per
  release from those notes, not per day. Do not call the vault folder a changelog; two things with that name
  cost a round trip every time.
- **UI work starts at `docs/ui-overhaul-plan.md`**, and the mock-ups in
  `/mnt/data/DEV/app mockups/mochil/mobile mockups/` outrank it: their filenames carry rulings
  (`dont take the genre showing or ai sorted`, `except for that flac lossless pill`).
- Trust verified behaviour over comments: several packages carry stale comments
  about what the code used to do.
- Machine/service map and cross-project notes:
  `/mnt/data/media/resilio/data/obsidian/agent/Map — where is what.md`.

## Traps
- **A field the settings page is shown must be dropped before saving.** `settings.Read()` adds display-only
  values (`password_configured`, `effective_username`, `public_url_source`); the browser sends the whole document
  back and the config decoder is strict, so anything added there without a matching `delete` in `Update()` makes
  every save fail with `unknown field`, not just the one being edited.
- **Changing a stylesheet means bumping its `?v=` and re-recording.** `file.css?v=N` is served
  `immutable` for a year, so the URL is the cache key: edit the CSS without bumping and returning visitors
  keep the old sheet. Bump the number in every page that references it, then run
  `RECORD_ASSET_VERSIONS=1 node --test internal/web/static_test/asset-versions.test.mjs` and commit the
  updated `static_test/asset-versions.json`; `npm run test:frontend` fails until both are done.

## Changelog entries are written for a stranger

- Third person, describing what the software does now. No quotes from a conversation, no "as you asked", no
  "you" meaning one person — the reader installed this from a releases page and has never met anyone here.
- State the behaviour, not the effort: "the voice picker now applies" beats a paragraph about why it did not before.
- One entry per thing a person would notice. Internal tidying, test fixes and tooling belong in the commit
  message, not in the changelog.

## Every release: the README and its pictures

- The README is part of the release, not documentation that catches up later. It carries the current feature
  summary, the current theme names and the current install command.
- Regenerate the screenshots in the same pass: `./scripts/ui-demo.sh`, then
  `node web/scripts/capture-screenshots.mjs`, then `./scripts/ui-demo.sh --stop`. They come from the
  disposable demo because its books are invented and its covers are drawn — a real library's covers are
  other people's artwork, and a public repository is the last place to republish them.
- Look at what it produced (`vision` on the PNGs, or open them). A screenshot of the wrong page, an
  empty grid or a stale build is worse than no screenshot, and 23 Nov 2026 produced all three at once.
- Describe what the interface does. Do not describe it as modelled on, a clone of, or in the style of
  another product — naming a competitor's design as the source of ours is a claim we do not need to make
  and do not want to defend. Referring to a file format or a library *source* ("a Calibre library is
  read-only") is a factual statement about compatibility and stays.

## Release cadence: batch, then ask

- **Do not publish a release for every fix.** Work accumulates in this tree; commit locally as changes
  land, run the full gate, and deploy the local container so Kevin can click through it. Publish and tag
  (`scripts/publish-public.sh --tag <version>`) only when he has looked at the build and said it is good —
  he asked for this after a run of one-release-per-fix left dozens of tags. A release is a checkpoint he
  has approved, not a log line.
- Version bumps follow the same rule: bump `VERSION` once for the batch, at the point it is going out,
  together with the changelog entries for everything in it.

## Looking at the interface

- **Two apps, two tools.** The new app (`web/`, served at `/`) is checked by Playwright: `npm run test:visual`
  (42 gallery baselines, 3 engines) and `npm run test:e2e` (18 shell checks). The retired shell (at `/legacy`) is
  checked by `scripts/ui-demo.sh` + `node scripts/browser-ui-sweep.mjs`, which drive its selectors and therefore
  point at `/legacy` — run them against `/` and every page reports as unopenable. Its surface list is itself stale:
  expect ~24 pages to report "could not open" (surfaces the shell no longer has, plus library names the disposable
  demo does not use). Read the 90 that do open, and retire the tool once import triage moves out of `/legacy`.
- `scripts/ui-demo.sh` boots a disposable instance with six invented books in two libraries (nothing real,
  removed by `--stop`) and refuses to start if `/tmp/mochil-ui-demo/mochil` is older than the tree, because a
  stale demo answers on the same port and describes code that no longer exists. The sweep walks every page at
  desktop/tablet/phone in both themes and writes screenshots plus a `report.json` of measured defects (overflow,
  small targets, unlabelled controls, clipped text, low contrast). Read the report, then LOOK at the
  screenshots — the measurements find only what can be measured, and the pages that look wrong are often
  visually wrong for reasons no rule catches.
- **The Android emulators live on Kevin's Windows PC, not on this box** — `adb devices` here is always empty.
  Reach them over SSH (cmd shell, adb not on PATH):
  `ssh -i /root/.ssh/hermes_dev kevin@192.168.50.20 "%LOCALAPPDATA%\Android\Sdk\platform-tools\adb.exe devices"`.
  TV emulator is `emulator-5554` (phone `emulator-5556` only when started). Screenshot:
  `ssh … "<adb> -s emulator-5554 exec-out screencap -p" > shot.png`; install: `scp` the APK to `C:/Users/kevin/`,
  then `<adb> install -r`. Run the card's device acceptance steps this way instead of reporting them unverifiable;
  if the PC is off (no answer on :22), say so.
