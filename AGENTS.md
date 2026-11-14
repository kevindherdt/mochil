# BoboBooks (opdshelf)

Self-hosted OPDS book/audiobook/video server with a web UI, an Android app and a
KOReader plugin. Go module `opdshelf`, Go 1.26.

## Layout

| Path | What lives there |
|---|---|
| `cmd/opdshelf` | server entrypoint |
| `internal/` | Go packages — `web`, `audio`, `video`, `reading`, `catalog`, `wiki`, `document`, `koreader*`, `bookstats`, `narration`, … |
| `internal/web/static` | web UI (vanilla JS/CSS, e-ink aware) |
| `internal/web/koreader_plugin` | KOReader Lua plugin: `core.lua`, `main.lua`, `test/run.lua` |
| `android/` | Kotlin app; flavors `direct`/`store`, build types `debug`/`optimized`/`release` |
| `config/config.json` | server config, read at startup |
| `compose*.yaml` | deployment (`compose.yaml`, `.override`, `.narration`, `.calibre`) |
| `scripts/` | `check-module-sizes.sh`, install/smoke helpers |
| `hindsight/` | Hindsight memory stack (separate compose project) |

## Gates — run before claiming anything is done

From `.github/workflows/ci.yml`:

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

## Deploy

```sh
docker compose -f compose.yaml -f compose.override.yaml -f compose.narration.yaml up -d --build
```

Host port `8099` → container `8080`. Verify with `docker inspect` health plus
`curl -fsS http://127.0.0.1:8099/healthz`. Add `-f compose.calibre.yaml` only for
Calibre-backed libraries.

## Gotchas that cost real time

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
   (`BoboBooks.release`) and `internal/web/koreader_plugin_package.go`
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
   e-ink panels. Use the tokens; see the `bobobooks-eink-ui` skill for the
   conventions.

## Conventions

- One changelog note per day under `bobobooks changelog/YYYY-MM-DD.md` in the
  Obsidian vault, and a matching entry in `internal/changelog/changelog.json`.
- Trust verified behaviour over comments: several packages carry stale comments
  about what the code used to do.
- Machine/service map and cross-project notes:
  `/mnt/data/media/resilio/data/obsidian/notes/Agent/default/map.md`.
