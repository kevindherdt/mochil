# Editor: tasks instead of a chain

## What is wrong today

- Every tool (Find ISBNs, Find Hardcover matches, Ask Hermes, Clean up titles) writes its proposals into one shared
  `changes` map. One "Stage N" button consumes whatever happens to be computed right now, so the button means something
  different depending on which tool ran last.
- Discarding is per **book**, in a list persisted per library. Discarding a book therefore hides it from *every* tool:
  discard the found ISBNs and the matches for those same books vanish too, which reads as "the match run ignored them".
- The only way to reach a result is to re-run the tool and hope the counts line up. There is no record of what was found,
  when, how much of it was used, or what is still outstanding.
- Results also live in three different places (job status endpoints, `isbn.Result`, `bulkMatch`) with no single view.

## What replaces it

One **Tasks** panel, one row per run, each row owning its own result set and its own life:

```
Find ISBNs           41 found · 8 used · run 10:41   [Review] [Discard rest] [Re-run]
Hardcover matches    12 clear, 5 unsure · run 10:38   [Review] [Discard rest] [Re-run]
Clean up titles     251 proposed · not staged        [Review] [Discard] [Re-run]
```

Rules that follow from that shape:

1. **A task owns its results.** Discarding a task hides that task's rows, not the books, from that task. Another tool's
   results for the same book are untouched. This is the specific thing that confused the last run.
2. **Staging is per task.** "Stage this task" is inside the row; the review panel then shows each change with the task it
   came from, so a 251-row title diff and a 41-row ISBN fill can be reviewed and applied independently in one sitting.
3. **The chain disappears.** No more "cancel ISBNs, then matches appear, then discard those". Opening the panel lists
   everything that ever ran for the library, finished or running, with its counts.
4. **A task is resumable and inspectable.** The row shows found / used / left, so an interrupted run is visible instead of
   silently forgotten (today a torn-down poll leaves the columns stale).
5. **Per-book "set aside" stays**, because it is genuinely useful ("I never want this book matched by anything"), but it
   becomes an explicit action in the row's menu, never the side effect of discarding results.

## Server work

- `GET /api/metadata/editor/tasks?library=` — one list: for each tool, its state (idle / running / finished), counts
  (found, used, left), and when it last ran. Built from the stores that already hold the data: `isbn.Result`,
  `bulkMatch`, the job status for `isbn-find:<lib>` and `hardcover-match:<lib>`, plus the title-cleanup preview.
- `POST /api/metadata/editor/tasks/<tool>/dismiss` — a per-tool dismissal set, replacing the per-library book list as the
  thing the staging count is computed against.
- Keep `POST /api/metadata/editor/isbn` (one-shot proposal) only if a test or export still needs it; otherwise it is dead
  weight.

## Web work

- New `TasksPanel` primitive in `ui/`, opened from the Tools button: one row per task, counts on the left, actions on the
  right, keyboard reachable, all colours from tokens.
- `EditorScreen` stops holding one `dismissed` list; each task component holds its own, loaded from the server.
- Review panel gains a source label per change ("From Find ISBNs", "From Clean up titles").

## Cost, honestly

Server ~150–200 lines plus tests; web ~500–650 lines plus tests, and it touches the staging path every tool uses. It is
a day, not an hour, and it wants its own release rather than being bolted onto 0.2.0.

## Suggested order

1. Publish 0.2.0 as it stands (cleanup rules, editor load, the fixes) — it is verified and the task panel does not change
   what it does, only how results are reached.
2. Build the task panel as 0.3.0, with the per-task dismissal replacing the per-library one.
