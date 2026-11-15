# Bug-hunt: internal/ingest (imported.go + inference.go)

## Files read
- /mnt/data/DEV/opds/internal/ingest/imported.go (all 91 lines)
- /mnt/data/DEV/opds/internal/ingest/inference.go (all 238 lines)

## Functions checked
imported.go: `newImportedStore`, `(*ImportedStore).Mark`, `(*ImportedStore).Has`, `(*Executor).Imported`, `(*Executor).seedImported`.
Callers: `NewExecutor` (executor.go:61) constructs `imported: newImportedStore(journal.path)` and calls `seedImported()`; `(*Executor).child` shares the parent store (`child.imported = e.imported`) at executor.go:459 then re-seeds; `(*Executor).markImported` calls `e.imported.Mark(paths...)` after a commit.
Tests: executor_test.go:400-429 cover Has-before-copy, Has-after-copy, cross-process restart, and journal-seeding when the mark file is deleted.

inference.go: `InferPath`, `inferPublication`, `inferVideo`, `inferMusic`, `extractIdentifiers`, `cleanYear`, `cleanPublicationTitle`, `display`, `displayFilename`, `Proposal.add`. All package-level regexp vars compile (fresh `-count=1` test run confirms MustCompile executed).

## go vet / go test
`go vet ./internal/ingest/` — clean (no output).
`go test ./internal/ingest/ -count=1` — ok (0.139s), not cached.

## Finding: No bug found.

## What I ruled out (candidate checks + triggering sequences)
1. ImportedStore race across devices/processes: `Mark` serializes all in-memory mutation under `s.mu`, and disk writes go through tmp-file + `os.Rename` (atomic replace) so no two writers corrupt the JSON. The one "lost update" case — process B reads the mark file before process A writes A's additions, so B's on-disk write can drop A's path — is explicitly documented best-effort in the `Mark` comment ("a lost mark only means a book is offered again") and imports are idempotent re-copies, so it is not a bug.
2. `seedImported` / `markImported` calling `Mark` with zero paths: guarded by `if len(paths) == 0 { return }` in `Mark`, so no empty write / empty file.
3. Nil store: `Mark` and `Has` both guard `s == nil`; `seedImported` calls `e.imported.Mark` which is also nil-safe.
4. Slice index out-of-range in inference: every `parts[len-3]/len-2` access is preceded by `len(parts) >= 3`; `inferVideo` string slicing guards on `len(p.Series)`.
5. `strconv` conversions in `inferMusic` track prefix: `match[1]` (disc) may be empty when the optional leading group is skipped, but the error is discarded (`p.Disc, _ = ...`) yielding Disc=0, guarded by `if p.Disc > 0` before the evidence is added — no panic, no bogus value.
6. Regex flags `(?i)` / `(?:...)` are valid RE2 and compile (fresh test run confirms).

## Proposed diff
None.

## Why it is safe
Both files are heavily guarded (nil checks, atomic writes, documented best-effort semantics, bounds-checked indexing). No function has an unchecked panic path or a leak. Reporting clean is the correct result.
