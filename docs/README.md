# docs

Design records that are still true. Almost all of this is excluded from the public export
(`scripts/export-public.sh` skips `docs/`), so this is the private engineering record, not
published documentation. Three files are named individually in the export's `root_files` and do
ship: `ARCHITECTURE_ROADMAP.md`, `NARRATION.md` and `design-tokens.md` — write those for a
stranger, because a reader of the public repository sees them. The rest is ours.

## What lives here

| Path | What it is |
|---|---|
| `codex/` | Compiled knowledge about this codebase — architecture, decisions, traps. **Every claim about code cites `path:line`.** Start at `codex/index.md`. |
| `rewrite-plan.md`, `rewrite-progress.md`, `rewrite-parity.md` | The web UI rewrite: master plan, live tracker, parity checklist. |
| `ui-overhaul-plan.md`, `design-tokens.md`, `phone-shell-spec.md` | Visual specification and design tokens. |
| `ARCHITECTURE_ROADMAP.md`, `ANDROID_ROADMAP.md`, `MUSIC_EXPERIENCE_ROADMAP.md` | Forward-looking roadmaps. |
| `NARRATION.md`, `PERFORMANCE.md`, `RELEASING.md`, `STORE_DISTRIBUTION.md` | Standing operational and subsystem records. |
| `*-plan.md`, `*-tasks-plan.md` | Plans for a specific piece of work, kept while the work is live. |
| `MULTI_USER_DECISION.md`, `MULTI_USER_ISOLATION.md` | The approved multi-user policy and the evidence behind it. |
| `INGEST_AND_LIBRARY_MANAGEMENT.md`, `MEDIA_NAVIGATION.md`, `DIRECT_VIDEO_CAPABILITY.md` | How libraries are ingested and how media is navigated. |
| `HERMES_PLAN.md`, `assistant-roadmap.md`, `AVATAR.md` | The assistant and avatar modules. |
| `koreader-progress-persistence.md`, `PERFORMANCE_OPPORTUNITIES.md` | Known limitations and measurements — dated, still accurate. |

## What does not live here any more

On 2026-12-05, 127 dated one-off audits and superseded release notes
(`*_2026-11-18.md`, `ANDROID_RELEASE_0.16.*`, `*_AUDIT.md` from September–October)
were moved to `/mnt/data/DEV/archive/opds-2026-12-05/docs/`. They remain in git
history and on disk, but a repository that is about to be pushed should not open
with a year of concluded audits.

`/docs/*_2026-??-??*.md` is now gitignored, so a new dated audit will not be
committed by habit.

## Where findings go now

A fix that taught something durable belongs in `codex/` — one page plus its index
line, and a line in `codex/log.md`, citing `path:line`. A one-off investigation
that concludes belongs in the archive, not here. See the "Knowledge codex" section
of `AGENTS.md`.
