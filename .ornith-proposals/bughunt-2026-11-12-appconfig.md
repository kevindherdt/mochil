# Bughunt 2026-11-12 — internal/appconfig

## Files read
- /mnt/data/DEV/opds/internal/appconfig/config.go (510 lines) — full, top to bottom
- /mnt/data/DEV/opds/internal/appconfig/modules.go (85 lines) — full, top to bottom

## Functions checked
config.go: `Load`, `Decode`, `applyDefaults`, `(Config)ScanDuration`, `(Library)ScanDuration`, `(Config)Validate`, `validPlaybackQuality`, `isPublicationKind`, `pathsOverlap`, `(Hermes)HelperConfigured`, `(Hermes)Feature`.
modules.go: `ModuleForKind`, `(Config)ModuleEnabled`, `(Config)EnabledModules`, `(Config)validateModules`.
Commands: `go vet ./internal/appconfig/` (clean), `go test ./internal/appconfig/` (ok, all passing).

## Finding
No bug found.

## What I ruled out (each verified against callers / tests / triggering sequence)
- `cfg.RetiredExternalSources = nil` in `Decode`: discards legacy payload before validate/assembly. Confirmed intentional by test `TestDecodeAcceptsAndDiscardsRetiredExternalSources` (checks `len(cfg.RetiredExternalSources) == 0`).
- `ManagedIngest` path joining in `applyDefaults`: only runs when at least one root is set; both joined+cleaned. Validated by `TestDecodeResolvesManagedIngestRootsAndDefaultLimit` (expects `/config/incoming`, `/config/managed`, default 8<<30). The subsequent XOR check + `pathsOverlap` guard in Validate correctly reject a half-configured / overlapping pair — intended protection, not a leak.
- `pathsOverlap(left, right)`: standard `filepath.Rel` bidirectional containment check; equal dirs return true (Rel == "" → inside true), sibling dirs return false. No off-by-one.
- `WebReaderBridge *bool`: nil-defaulted to `true` in applyDefaults only when unset; callers deref after Decode. No nil-deref path.
- `Hermes.Feature`: explicit map entry wins; default on for every feature except `library_play`, which defers to `NoLibraryPlay`. Matches comment and `HermesFeatures` list.
- `ModuleEnabled`: explicit `cfg.Modules[id]` wins; then `DefaultOn`; then presence of a library of that kind. Correct precedence.
- No goroutines, channels, or locks in either file → no race / lock-release-too-early risk. `Load` closes its file via `defer`. No unchecked errors: every `os.Open`, decode, and parse returns/propagates its error.

## Proposed diff
None.

## Why it is safe
The package is heavily audited; all boundary logic (validation ordering, default application, pointer defaults) is covered by passing tests, vet is clean, and I could not construct any concrete triggering sequence for a race, leak, unchecked error, nil-deref, or off-by-one.
